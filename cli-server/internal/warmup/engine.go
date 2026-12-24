package warmup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"quota-cli-server/internal/config"
	"quota-cli-server/internal/logging"
	"quota-cli-server/internal/selection"
)

const (
	agyModelsCacheTTL     = 5 * time.Minute
	errorDetailLimit      = 300
	errorResponseLimit    = 500
	maxProcessOutputRunes = 300
)

var modelIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]*$`)

// Failure is a structured warm-up failure. Fields are private so a custom
// Warmer cannot mark arbitrary text as public; the engine builds both the
// fixed-category public error message and a private diagnostic detail. Error()
// returns the diagnostic (used for logs and, after sanitization and bounding,
// the HTTP detail field); PublicMessage() is the short HTTP error category.
type Failure struct {
	public string
	detail string
}

func newFailure(public, detail string) *Failure {
	return &Failure{public: public, detail: detail}
}

func (f *Failure) Error() string {
	if f.detail != "" {
		return f.detail
	}
	return f.public
}

// PublicMessage is the short HTTP "error" category. The fuller diagnostic is
// available through Error() and is sanitized/bounded before being exposed as
// the HTTP "detail" field.
func (f *Failure) PublicMessage() string { return f.public }

func tailRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) > maxRunes {
		runes = runes[len(runes)-maxRunes:]
	}
	return string(runes)
}

// sanitizedTruncatedStream sanitizes a captured stream and handles the case
// where the 16 KiB tail started in the middle of a physical line. If the
// retained text contains any credential trigger, the surviving token body
// could be orphaned from its prefix, so omit the whole stream. Otherwise drop
// the incomplete first line and keep the rest.
func sanitizedTruncatedStream(text string, truncated, midLine bool) string {
	if !truncated || !midLine {
		return logging.Sanitize(text, 0)
	}
	if strings.Contains(logging.Sanitize(text, 0), "<redacted>") {
		return ""
	}
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		return logging.Sanitize(text[index+1:], 0)
	}
	return ""
}

// processOutput formats bounded tails of the captured streams for a failure
// detail. stdout and stderr may both contain the actual error, so both are
// included with labels, sharing one total budget (not one budget each).
func processOutput(res procResult) string {
	const (
		stderrPrefix = "stderr: "
		stdoutPrefix = "stdout: "
		separator    = "; "
	)
	stderr := strings.TrimSpace(sanitizedTruncatedStream(
		res.Stderr, res.StderrTruncated, res.StderrMidLine))
	stdout := strings.TrimSpace(sanitizedTruncatedStream(
		res.StdoutTail, res.StdoutTailTruncated, res.StdoutTailMidLine))
	switch {
	case stderr != "" && stdout != "":
		per := (maxProcessOutputRunes -
			utf8.RuneCountInString(stderrPrefix) - utf8.RuneCountInString(stdoutPrefix) -
			utf8.RuneCountInString(separator)) / 2
		if per < 1 {
			per = 1
		}
		return stderrPrefix + tailRunes(stderr, per) + separator +
			stdoutPrefix + tailRunes(stdout, per)
	case stderr != "":
		budget := maxProcessOutputRunes - utf8.RuneCountInString(stderrPrefix)
		return stderrPrefix + tailRunes(stderr, budget)
	case stdout != "":
		budget := maxProcessOutputRunes - utf8.RuneCountInString(stdoutPrefix)
		return stdoutPrefix + tailRunes(stdout, budget)
	default:
		return ""
	}
}

// appendFailureOutput keeps the short public category intact and appends the
// detailed subprocess context to the private detail used for logs/API detail.
func appendFailureOutput(f *Failure, res procResult) *Failure {
	if f == nil {
		return nil
	}
	output := processOutput(res)
	if output == "" {
		return f
	}
	detail := f.detail
	if detail == "" {
		detail = f.public
	}
	return newFailure(f.public, detail+"; "+output)
}

// Engine runs the built-in warm-up commands. It never reads CLI credential
// files; it only reads the Codex model catalog and the output of `agy models`.
type Engine struct {
	cfg      config.Config
	logger   *logging.Logger
	agyCache *agyModelCache
	now      func() time.Time
}

// New creates an Engine for cfg. A nil logger discards log output.
func New(cfg config.Config, logger *logging.Logger) *Engine {
	return &Engine{
		cfg:      cfg,
		logger:   logger,
		agyCache: newAgyModelCache(agyModelsCacheTTL, time.Now),
		now:      time.Now,
	}
}

// Warm runs the built-in command for target and returns nil only when the
// CLI exited with code 0. Target is the only request-controlled input.
func (e *Engine) Warm(ctx context.Context, target string) error {
	if !IsSupportedTarget(target) {
		err := e.cleanError(unsupportedTargetError(target))
		e.logger.Errorf("warmup target=%s result=failed exit_code=-1 error=%q", target, logging.Sanitize(err.Error(), errorDetailLimit))
		return err
	}

	start := e.now()
	timeout := e.cfg.Timeout()
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	p, err := e.buildPlan(runCtx, target)
	if err != nil {
		err = e.cleanError(err)
		e.logger.Errorf("warmup target=%s result=failed exit_code=-1 duration=%s error=%q",
			target, formatDuration(e.now().Sub(start)), logging.Sanitize(err.Error(), errorDetailLimit))
		return err
	}

	res := runProcess(runCtx, p)
	duration := e.now().Sub(start)

	var failure *Failure
	switch {
	case res.TimedOut:
		message := fmt.Sprintf("%s warmup timed out after %s", p.what, timeout)
		failure = newFailure(message, message)
	case res.Canceled:
		message := fmt.Sprintf("%s warmup was canceled", p.what)
		failure = newFailure(message, message)
	case res.StartErr != nil:
		failure = newFailure(fmt.Sprintf("could not start %s", p.what),
			fmt.Sprintf("could not start %s: %v", p.what, res.StartErr))
	case res.ExitCode != 0:
		message := fmt.Sprintf("%s warmup failed (exit %d)", p.what, res.ExitCode)
		failure = newFailure(message, message)
	case res.WaitErr != nil:
		failure = newFailure(fmt.Sprintf("%s warmup failed", p.what),
			fmt.Sprintf("%s warmup failed: %v", p.what, res.WaitErr))
	}
	if failure != nil {
		failure = appendFailureOutput(failure, res)
		cleaned := e.cleanError(failure)
		e.logger.Errorf("warmup target=%s result=failed exit_code=%d model=%s duration=%s error=%q",
			target, res.ExitCode, logModel(p.model), formatDuration(duration), logging.Sanitize(cleaned.Error(), errorDetailLimit))
		return cleaned
	}

	e.logger.Infof("warmup target=%s result=ok exit_code=0 model=%s duration=%s",
		target, logModel(p.model), formatDuration(duration))
	return nil
}

func (e *Engine) buildPlan(ctx context.Context, target string) (*plan, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("cannot determine user home directory: %w", err)
	}
	if home == "" {
		return nil, errors.New("cannot determine user home directory")
	}
	home = filepath.Clean(home)
	if info, err := os.Stat(home); err != nil {
		return nil, fmt.Errorf("user home directory %q is not accessible: %v", home, err)
	} else if !info.IsDir() {
		return nil, fmt.Errorf("user home directory %q is not a directory", home)
	}

	env := baseEnvironment()
	switch target {
	case TargetChatGPT:
		codexPath, err := resolveExecutable(e.cfg.Codex.Path, "codex", "codex.path", home)
		if err != nil {
			return nil, err
		}
		workdir, err := resolveWorkdir(e.cfg.Workdir, home)
		if err != nil {
			return nil, err
		}
		model := e.cfg.Codex.Model
		if model != "" {
			if err := validateModelID(model); err != nil {
				return nil, fmt.Errorf("invalid codex.model in config: %w", err)
			}
		} else {
			model = selection.SelectCodexModel(filepath.Join(home, ".codex", "models_cache.json"))
			// The catalog is local but still not trusted as an argument boundary;
			// the configured model has the same regex/length validation.
			if model != "" {
				if err := validateModelID(model); err != nil {
					e.logger.Warnf("ignoring invalid auto-selected codex model %q: %v", model, err)
					model = ""
				}
			}
		}
		args := []string{
			"exec",
			"--ephemeral",
			"--json",
			"--skip-git-repo-check",
			"--disable", "hooks",
			"--sandbox", "read-only",
			"-c", "model_reasoning_effort=low",
		}
		if model != "" {
			args = append(args, "-m", model)
		}
		args = append(args, "ok")
		return e.makePlan("codex", codexPath, args, workdir, env, model)

	case TargetAntigravityGemini, TargetAntigravityThreeParty:
		agyPath, err := resolveExecutable(e.cfg.Antigravity.Path, "agy", "antigravity.path", home)
		if err != nil {
			return nil, err
		}
		workdir, err := resolveWorkdir(e.cfg.Workdir, home)
		if err != nil {
			return nil, err
		}
		env = append(env, "AGY_CLI_NONINTERACTIVE_HEADLESS=1")

		pool := selection.PoolGemini
		override := e.cfg.Antigravity.GeminiModel
		field := "antigravity.gemini_model"
		if target == TargetAntigravityThreeParty {
			pool = selection.PoolThreeParty
			override = e.cfg.Antigravity.ThreePartyModel
			field = "antigravity.three_party_model"
		}
		model := override
		if model != "" {
			if err := validateModelID(model); err != nil {
				return nil, fmt.Errorf("invalid %s in config: %w", field, err)
			}
		} else {
			models, err := e.agyModels(ctx, agyPath, workdir, env)
			if err != nil {
				return nil, err
			}
			chosen, ok := selection.SelectAgyModel(models, pool)
			if !ok {
				return nil, fmt.Errorf("no %s model found in \"agy models\" output; set %s in config to choose one explicitly", poolName(pool), field)
			}
			model = chosen.ID
		}
		args := []string{"-p", "hi", "--model", model, "--output-format", "json"}
		return e.makePlan("agy", agyPath, args, workdir, env, model)

	default:
		return nil, unsupportedTargetError(target)
	}
}

func (e *Engine) makePlan(what, path string, args []string, workdir string, env []string, model string) (*plan, error) {
	inv, err := invocationFor(runtime.GOOS, path, args, commandInterpreter())
	if err != nil {
		return nil, err
	}
	return &plan{what: what, model: model, inv: inv, workdir: workdir, env: env}, nil
}

func (e *Engine) agyModels(ctx context.Context, agyPath, workdir string, env []string) ([]selection.AgyModel, error) {
	if models, ok := e.agyCache.get(agyPath); ok {
		return models, nil
	}
	inv, err := invocationFor(runtime.GOOS, agyPath, []string{"models"}, commandInterpreter())
	if err != nil {
		return nil, err
	}
	res := runProcess(ctx, &plan{what: "agy models", inv: inv, workdir: workdir, env: env})
	switch {
	case res.TimedOut:
		message := fmt.Sprintf("agy models timed out after %s", e.cfg.Timeout())
		return nil, appendFailureOutput(newFailure(message, message), res)
	case res.Canceled:
		return nil, appendFailureOutput(newFailure("agy models was canceled", "agy models was canceled"), res)
	case res.StartErr != nil:
		return nil, appendFailureOutput(newFailure("could not start agy models",
			fmt.Sprintf("could not start agy models: %v", res.StartErr)), res)
	case res.ExitCode != 0:
		message := fmt.Sprintf("agy models failed (exit %d)", res.ExitCode)
		return nil, appendFailureOutput(newFailure(message, message), res)
	case res.WaitErr != nil:
		return nil, appendFailureOutput(newFailure("agy models failed",
			fmt.Sprintf("agy models failed: %v", res.WaitErr)), res)
	}
	models := selection.ParseAgyModels(res.Stdout)
	if len(models) == 0 {
		message := "agy models returned no tab-separated model rows (agy 1.1.12 or newer is required, or set a model in config)"
		if output := processOutput(res); output != "" {
			message += "; " + output
		}
		return nil, errors.New(message)
	}
	e.agyCache.set(agyPath, models)
	return models, nil
}

func (e *Engine) cleanError(err error) error {
	if err == nil {
		return nil
	}
	var failure *Failure
	if errors.As(err, &failure) {
		return newFailure(failure.public, logging.Sanitize(failure.Error(), errorResponseLimit))
	}
	return errors.New(logging.Sanitize(err.Error(), errorResponseLimit))
}

func poolName(pool string) string {
	if pool == selection.PoolThreeParty {
		return "Claude/GPT"
	}
	return "Gemini"
}

func logModel(model string) string {
	if model == "" {
		return "-"
	}
	return model
}

func formatDuration(d time.Duration) string {
	return d.Round(time.Millisecond).String()
}

func baseEnvironment() []string {
	env := os.Environ()
	env = append(env, "NO_COLOR=1")
	return env
}

func validateModelID(id string) error {
	if len(id) > 128 || !modelIDPattern.MatchString(id) {
		return errors.New("model id must be 1-128 characters matching [A-Za-z0-9][A-Za-z0-9._:/@+-]*")
	}
	return nil
}

func resolveExecutable(configured, defaultName, field, home string) (string, error) {
	configured = strings.TrimSpace(configured)
	if configured == "" {
		resolved, err := exec.LookPath(defaultName)
		if err != nil {
			return "", fmt.Errorf("%s executable not found in PATH (install it or set %s in config): %v", defaultName, field, err)
		}
		return absolutePath(resolved), nil
	}

	expanded := expandPath(configured, home)
	if expanded == "" {
		return "", fmt.Errorf("%s in config is empty after path expansion", field)
	}
	if filepath.IsAbs(expanded) || hasPathSeparator(expanded) {
		if !filepath.IsAbs(expanded) {
			expanded = filepath.Join(home, expanded)
		}
		expanded = filepath.Clean(expanded)
		info, err := os.Stat(expanded)
		if err != nil {
			return "", fmt.Errorf("%s %q is not accessible: %v", field, expanded, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("%s %q is a directory, not an executable", field, expanded)
		}
		return expanded, nil
	}

	resolved, err := exec.LookPath(expanded)
	if err != nil {
		return "", fmt.Errorf("%s %q not found in PATH: %v", field, expanded, err)
	}
	return absolutePath(resolved), nil
}

func absolutePath(path string) string {
	if absolute, err := filepath.Abs(path); err == nil {
		return absolute
	}
	return path
}

func hasPathSeparator(value string) bool {
	return strings.ContainsAny(value, `/\`)
}

func resolveWorkdir(configured, home string) (string, error) {
	configured = strings.TrimSpace(configured)
	if configured == "" {
		return home, nil
	}
	dir := expandPath(configured, home)
	if dir == "" {
		return "", errors.New("workdir in config is empty after path expansion")
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(home, dir)
	}
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("workdir %q is not accessible: %v", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workdir %q is not a directory", dir)
	}
	return dir, nil
}

var percentVarPattern = regexp.MustCompile(`%([A-Za-z_][A-Za-z0-9_]*)%`)

// expandPath expands $VAR, ${VAR}, %VAR%, and a leading ~ in config paths.
// Values are the local user's own configuration; nothing here is executed.
func expandPath(value, home string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = os.ExpandEnv(value)
	value = percentVarPattern.ReplaceAllStringFunc(value, func(match string) string {
		name := match[1 : len(match)-1]
		if expanded, ok := os.LookupEnv(name); ok {
			return expanded
		}
		return match
	})
	switch {
	case value == "~":
		return home
	case strings.HasPrefix(value, "~/"), strings.HasPrefix(value, `~\`):
		return filepath.Join(home, value[2:])
	default:
		return value
	}
}

type agyModelCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	entries map[string]agyModelCacheEntry
}

type agyModelCacheEntry struct {
	fetched time.Time
	models  []selection.AgyModel
}

func newAgyModelCache(ttl time.Duration, now func() time.Time) *agyModelCache {
	if ttl <= 0 {
		ttl = agyModelsCacheTTL
	}
	if now == nil {
		now = time.Now
	}
	return &agyModelCache{ttl: ttl, now: now, entries: make(map[string]agyModelCacheEntry)}
}

func (c *agyModelCache) get(key string) ([]selection.AgyModel, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if c.now().Sub(entry.fetched) > c.ttl {
		delete(c.entries, key)
		return nil, false
	}
	return append([]selection.AgyModel(nil), entry.models...), true
}

func (c *agyModelCache) set(key string, models []selection.AgyModel) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = agyModelCacheEntry{
		fetched: c.now(),
		models:  append([]selection.AgyModel(nil), models...),
	}
}
