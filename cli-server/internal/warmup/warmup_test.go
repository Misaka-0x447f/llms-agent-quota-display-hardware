package warmup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"quota-cli-server/internal/config"
	"quota-cli-server/internal/logging"
)

func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func writeExecutable(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake CLI: %v", err)
	}
	return path
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	text := strings.TrimSuffix(string(data), "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func readTrimmed(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return strings.TrimSpace(string(data))
}

func TestWarmCodexSuccessArgsAndEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	workdir := filepath.Join(dir, "work")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	argsFile := filepath.Join(dir, "args.txt")
	cwdFile := filepath.Join(dir, "cwd.txt")
	noColorFile := filepath.Join(dir, "no_color.txt")
	t.Setenv("ARGS_FILE", argsFile)
	t.Setenv("CWD_FILE", cwdFile)
	t.Setenv("NO_COLOR_FILE", noColorFile)

	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf '%s\n' "$@" > "$ARGS_FILE"
printf '%s\n' "$PWD" > "$CWD_FILE"
printf '%s\n' "$NO_COLOR" > "$NO_COLOR_FILE"
exit 0
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	cfg.Workdir = workdir

	if err := New(cfg, nil).Warm(context.Background(), TargetChatGPT); err != nil {
		t.Fatalf("Warm: %v", err)
	}
	wantArgs := []string{
		"exec", "--ephemeral", "--json", "--skip-git-repo-check",
		"--disable", "hooks", "--sandbox", "read-only",
		"-c", "model_reasoning_effort=low", "-m", "gpt-test-mini", "ok",
	}
	gotArgs := readLines(t, argsFile)
	if strings.Join(gotArgs, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("codex args = %q\nwant %q", gotArgs, wantArgs)
	}
	wantCWD, _ := filepath.EvalSymlinks(workdir)
	gotCWD, _ := filepath.EvalSymlinks(strings.TrimSpace(readTrimmed(t, cwdFile)))
	if gotCWD != wantCWD {
		t.Errorf("codex cwd = %q, want %q", gotCWD, wantCWD)
	}
	if got := readTrimmed(t, noColorFile); got != "1" {
		t.Errorf("NO_COLOR = %q, want 1", got)
	}
}

func TestWarmCodexUsesCacheModelAndHomeWorkdir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	home := fakeHome(t)
	cacheDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cache := `{"models":[
	  {"slug":"gpt-flagship","priority":100,"description":"Flagship"},
	  {"slug":"gpt-cache-mini","priority":2,"description":"cheap and fast"}
	]}`
	if err := os.WriteFile(filepath.Join(cacheDir, "models_cache.json"), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	cwdFile := filepath.Join(dir, "cwd.txt")
	t.Setenv("ARGS_FILE", argsFile)
	t.Setenv("CWD_FILE", cwdFile)
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf '%s\n' "$@" > "$ARGS_FILE"
printf '%s\n' "$PWD" > "$CWD_FILE"
exit 0
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	if err := New(cfg, nil).Warm(context.Background(), TargetChatGPT); err != nil {
		t.Fatalf("Warm: %v", err)
	}
	gotArgs := readLines(t, argsFile)
	joined := strings.Join(gotArgs, " ")
	if !strings.Contains(joined, "-m gpt-cache-mini") {
		t.Errorf("args = %q, want -m gpt-cache-mini", gotArgs)
	}
	wantHome, _ := filepath.EvalSymlinks(home)
	gotCWD, _ := filepath.EvalSymlinks(readTrimmed(t, cwdFile))
	if gotCWD != wantHome {
		t.Errorf("default workdir = %q, want home %q", gotCWD, wantHome)
	}
}

func TestWarmCodexIgnoresInvalidCacheModelSlug(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	home := fakeHome(t)
	cacheDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cache := `{"models":[{"slug":"gpt cache mini","priority":2,"description":"cheap and fast"}]}`
	if err := os.WriteFile(filepath.Join(cacheDir, "models_cache.json"), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	t.Setenv("ARGS_FILE", argsFile)
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf '%s\n' "$@" > "$ARGS_FILE"
exit 0
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	if err := New(cfg, nil).Warm(context.Background(), TargetChatGPT); err != nil {
		t.Fatalf("Warm: %v", err)
	}
	gotArgs := readLines(t, argsFile)
	joined := strings.Join(gotArgs, " ")
	if strings.Contains(joined, "-m") {
		t.Errorf("invalid auto-selected model was passed to codex: %q", gotArgs)
	}
}

func TestWarmCodexOmitsModelWhenCacheUnavailable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	t.Setenv("ARGS_FILE", argsFile)
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf '%s\n' "$@" > "$ARGS_FILE"
exit 0
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	if err := New(cfg, nil).Warm(context.Background(), TargetChatGPT); err != nil {
		t.Fatalf("Warm: %v", err)
	}
	args := readLines(t, argsFile)
	for _, arg := range args {
		if arg == "-m" {
			t.Fatalf("args = %q, should omit -m when no model is known", args)
		}
	}
	if len(args) == 0 || args[len(args)-1] != "ok" {
		t.Errorf("args = %q, want final prompt ok", args)
	}
}

func TestWarmCodexFailureIsStructuredAndLogged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "logs", "server.log")
	logger, err := logging.Open(logPath, logging.Options{})
	if err != nil {
		t.Fatalf("open logger: %v", err)
	}
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
echo "Authorization: Bearer sk-1234567890abcdef" >&2
echo "codex exec failed: refusal"
exit 7
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	warmErr := New(cfg, logger).Warm(context.Background(), TargetChatGPT)
	if warmErr == nil {
		t.Fatal("Warm succeeded, want failure")
	}
	if !strings.Contains(warmErr.Error(), "exit 7") {
		t.Errorf("error = %q, want exit 7", warmErr)
	}
	if !strings.Contains(warmErr.Error(), "stderr:") ||
		!strings.Contains(warmErr.Error(), "refusal") ||
		!strings.Contains(warmErr.Error(), "<redacted>") {
		t.Errorf("error missing sanitized stderr detail: %q", warmErr)
	}
	if strings.Contains(warmErr.Error(), "sk-1234567890abcdef") {
		t.Errorf("error leaked a token: %q", warmErr)
	}
	if err := logger.Close(); err != nil {
		t.Fatalf("close logger: %v", err)
	}
	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(logged)
	for _, want := range []string{"warmup target=chatgpt", "result=failed", "exit_code=7", "codex"} {
		if !strings.Contains(text, want) {
			t.Errorf("log missing %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "refusal") {
		t.Errorf("log missing sanitized subprocess detail:\n%s", text)
	}
	if strings.Contains(text, "sk-1234567890abcdef") {
		t.Errorf("log leaked a token:\n%s", text)
	}
}

func TestWarmCodexStartFailureHidesPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", "#!/nonexistent/interpreter\n")
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	var failure *Failure
	if !errors.As(err, &failure) {
		t.Fatalf("error = %v, want *Failure", err)
	}
	if failure.PublicMessage() != "could not start codex" {
		t.Errorf("public message = %q", failure.PublicMessage())
	}
	if !strings.Contains(err.Error(), script) {
		t.Errorf("private log detail should retain the path: %q", err)
	}
}

func TestWarmCodexTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
sleep 5
exit 0
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.CommandTimeoutSeconds = 1
	start := time.Now()
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	elapsed := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("Warm error = %v, want timeout", err)
	}
	if elapsed > 4*time.Second {
		t.Fatalf("timeout took %v, want about 1s", elapsed)
	}
}

func TestWarmRejectsUnsupportedOrUnknownTarget(t *testing.T) {
	fakeHome(t)
	cfg := config.Default()
	engine := New(cfg, nil)
	if err := engine.Warm(context.Background(), TargetClaude); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Errorf("claude error = %v, want not supported", err)
	}
	if err := engine.Warm(context.Background(), "unknown-target"); err == nil || !strings.Contains(err.Error(), "unknown target") {
		t.Errorf("unknown target error = %v", err)
	}
}

func TestWarmCodexMissingExecutable(t *testing.T) {
	fakeHome(t)
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Codex.Path = filepath.Join(dir, "does-not-exist")
	if err := New(cfg, nil).Warm(context.Background(), TargetChatGPT); err == nil || !strings.Contains(err.Error(), "not accessible") {
		t.Fatalf("error = %v, want inaccessible executable", err)
	}
}

func TestWarmCodexDefaultExecutableMissingFromPATH(t *testing.T) {
	fakeHome(t)
	t.Setenv("PATH", t.TempDir())
	cfg := config.Default()
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil || !strings.Contains(err.Error(), "not found in PATH") || !strings.Contains(err.Error(), "codex.path") {
		t.Fatalf("error = %v, want helpful PATH error", err)
	}
}

func TestWarmCodexInvalidModelIsRejectedBeforeRunning(t *testing.T) {
	fakeHome(t)
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
touch "$MARKER"
exit 0
`)
	t.Setenv("MARKER", marker)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test; touch /tmp/should-not-run"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil || !strings.Contains(err.Error(), "invalid codex.model") {
		t.Fatalf("error = %v, want invalid model error", err)
	}
	if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
		t.Fatalf("fake CLI ran despite invalid model (stat err=%v)", statErr)
	}
}

func TestWarmCodexMissingWorkdir(t *testing.T) {
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", "#!/bin/sh\nexit 0\n")
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Workdir = filepath.Join(dir, "missing")
	if err := New(cfg, nil).Warm(context.Background(), TargetChatGPT); err == nil || !strings.Contains(err.Error(), "workdir") {
		t.Fatalf("error = %v, want missing workdir", err)
	}
}

func agyScript(argsFile, modelsCountFile, modelsArgsFile, modelsHeadlessFile, cwdFile, noColorFile, headlessFile string) string {
	return `#!/bin/sh
if [ "$1" = "models" ]; then
  printf 'x\n' >> "$MODELS_COUNT_FILE"
  printf '%s\n' "$@" > "$MODELS_ARGS_FILE"
  printf '%s\n' "$AGY_CLI_NONINTERACTIVE_HEADLESS" > "$MODELS_HEADLESS_FILE"
  printf 'noise line without tab\n'
  printf '\033[2Kgemini-4-neon-high\tGemini 4 Neon (High)\n'
  printf 'gemini-3.8-flash-low\tGemini 3.8 Flash (Low)\n'
  printf 'gemini-3.8-flash-high\tGemini 3.8 Flash (High)\n'
  printf 'claude-haiku-4-5\tClaude Haiku 4.5\n'
  printf 'gpt-oss-120b\tGPT OSS 120B\n'
  exit 0
fi
printf '%s\n' "$@" > "$ARGS_FILE"
printf '%s\n' "$PWD" > "$CWD_FILE"
printf '%s\n' "$NO_COLOR" > "$NO_COLOR_FILE"
printf '%s\n' "$AGY_CLI_NONINTERACTIVE_HEADLESS" > "$HEADLESS_FILE"
exit 0
`
}

type agyEnvFiles struct {
	args, modelsCount, modelsArgs, modelsHeadless, cwd, noColor, headless string
}

func setupAgy(t *testing.T) (*agyEnvFiles, string) {
	t.Helper()
	fakeHome(t)
	dir := t.TempDir()
	files := &agyEnvFiles{
		args:           filepath.Join(dir, "args.txt"),
		modelsCount:    filepath.Join(dir, "models_count.txt"),
		modelsArgs:     filepath.Join(dir, "models_args.txt"),
		modelsHeadless: filepath.Join(dir, "models_headless.txt"),
		cwd:            filepath.Join(dir, "cwd.txt"),
		noColor:        filepath.Join(dir, "no_color.txt"),
		headless:       filepath.Join(dir, "headless.txt"),
	}
	t.Setenv("ARGS_FILE", files.args)
	t.Setenv("MODELS_COUNT_FILE", files.modelsCount)
	t.Setenv("MODELS_ARGS_FILE", files.modelsArgs)
	t.Setenv("MODELS_HEADLESS_FILE", files.modelsHeadless)
	t.Setenv("CWD_FILE", files.cwd)
	t.Setenv("NO_COLOR_FILE", files.noColor)
	t.Setenv("HEADLESS_FILE", files.headless)
	script := writeExecutable(t, dir, "agy", agyScript(files.args, files.modelsCount, files.modelsArgs, files.modelsHeadless, files.cwd, files.noColor, files.headless))
	return files, script
}

func TestWarmAgyGeminiAndThreePartyWithModelCache(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	files, script := setupAgy(t)
	workdir := filepath.Dir(script)
	cfg := config.Default()
	cfg.Antigravity.Path = script
	cfg.Workdir = workdir
	engine := New(cfg, nil)

	if err := engine.Warm(context.Background(), TargetAntigravityGemini); err != nil {
		t.Fatalf("Gemini warmup: %v", err)
	}
	wantArgs := []string{"-p", "hi", "--model", "gemini-3.8-flash-low", "--output-format", "json"}
	if got := readLines(t, files.args); strings.Join(got, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Errorf("Gemini args = %q, want %q", got, wantArgs)
	}
	if got := readLines(t, files.modelsArgs); strings.Join(got, "\x00") != "models" {
		t.Errorf("models args = %q, want [models]", got)
	}
	if got := readTrimmed(t, files.modelsHeadless); got != "1" {
		t.Errorf("models AGY_CLI_NONINTERACTIVE_HEADLESS = %q, want 1", got)
	}
	if got := readTrimmed(t, files.noColor); got != "1" {
		t.Errorf("NO_COLOR = %q, want 1", got)
	}
	if got := readTrimmed(t, files.headless); got != "1" {
		t.Errorf("AGY_CLI_NONINTERACTIVE_HEADLESS = %q, want 1", got)
	}
	wantCWD, _ := filepath.EvalSymlinks(workdir)
	gotCWD, _ := filepath.EvalSymlinks(readTrimmed(t, files.cwd))
	if gotCWD != wantCWD {
		t.Errorf("cwd = %q, want %q", gotCWD, wantCWD)
	}

	if err := engine.Warm(context.Background(), TargetAntigravityThreeParty); err != nil {
		t.Fatalf("3p warmup: %v", err)
	}
	wantThreeParty := []string{"-p", "hi", "--model", "gpt-oss-120b", "--output-format", "json"}
	if got := readLines(t, files.args); strings.Join(got, "\x00") != strings.Join(wantThreeParty, "\x00") {
		t.Errorf("3p args = %q, want %q", got, wantThreeParty)
	}
	if got := readLines(t, files.modelsCount); len(got) != 1 {
		t.Errorf("agy models invoked %d times, want 1 (short-lived model cache)", len(got))
	}
}

func TestWarmAgyModelCacheExpires(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	files, script := setupAgy(t)
	cfg := config.Default()
	cfg.Antigravity.Path = script
	engine := New(cfg, nil)
	now := time.Unix(1_800_000_000, 0)
	engine.agyCache.now = func() time.Time { return now }

	if err := engine.Warm(context.Background(), TargetAntigravityGemini); err != nil {
		t.Fatalf("first warmup: %v", err)
	}
	now = now.Add(agyModelsCacheTTL + time.Second)
	if err := engine.Warm(context.Background(), TargetAntigravityGemini); err != nil {
		t.Fatalf("second warmup: %v", err)
	}
	if got := readLines(t, files.modelsCount); len(got) != 2 {
		t.Errorf("agy models invoked %d times, want 2 after cache expiry", len(got))
	}
}

func TestWarmAgyConfiguredModelSkipsModelListing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	files, script := setupAgy(t)
	cfg := config.Default()
	cfg.Antigravity.Path = script
	cfg.Antigravity.ThreePartyModel = "claude-sonnet-4-5"
	if err := New(cfg, nil).Warm(context.Background(), TargetAntigravityThreeParty); err != nil {
		t.Fatalf("warmup: %v", err)
	}
	if _, err := os.Stat(files.modelsCount); !os.IsNotExist(err) {
		t.Fatalf("agy models ran despite configured model (stat err=%v)", err)
	}
	want := []string{"-p", "hi", "--model", "claude-sonnet-4-5", "--output-format", "json"}
	if got := readLines(t, files.args); strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("args = %q, want %q", got, want)
	}
}

func TestWarmAgyNoModelInPoolFailsClearly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "agy", `#!/bin/sh
if [ "$1" = "models" ]; then
  printf 'gemini-3.8-flash-low\tGemini 3.8 Flash (Low)\n'
  exit 0
fi
exit 0
`)
	cfg := config.Default()
	cfg.Antigravity.Path = script
	err := New(cfg, nil).Warm(context.Background(), TargetAntigravityThreeParty)
	if err == nil || !strings.Contains(err.Error(), "no Claude/GPT model found") {
		t.Fatalf("error = %v, want no model error", err)
	}
	if !strings.Contains(err.Error(), "antigravity.three_party_model") {
		t.Errorf("error = %v, want config field hint", err)
	}
}

func TestWarmAgyModelListTimeoutIsStructuredFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "agy", `#!/bin/sh
if [ "$1" = "models" ]; then
  sleep 5
  exit 0
fi
exit 0
`)
	cfg := config.Default()
	cfg.Antigravity.Path = script
	cfg.CommandTimeoutSeconds = 1
	err := New(cfg, nil).Warm(context.Background(), TargetAntigravityGemini)
	var failure *Failure
	if !errors.As(err, &failure) {
		t.Fatalf("error = %v, want *Failure", err)
	}
	if !strings.Contains(failure.PublicMessage(), "agy models timed out after") {
		t.Errorf("public message = %q", failure.PublicMessage())
	}
}

func TestWarmAgyModelListStartFailureIsStructured(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "agy", "#!/nonexistent/interpreter\n")
	cfg := config.Default()
	cfg.Antigravity.Path = script
	err := New(cfg, nil).Warm(context.Background(), TargetAntigravityGemini)
	var failure *Failure
	if !errors.As(err, &failure) {
		t.Fatalf("error = %v, want *Failure", err)
	}
	if failure.PublicMessage() != "could not start agy models" {
		t.Errorf("public message = %q", failure.PublicMessage())
	}
	if !strings.Contains(err.Error(), script) {
		t.Errorf("private detail should retain the path: %q", err)
	}
}

func TestTailBufferKeepsTheEnd(t *testing.T) {
	b := &tailBuffer{limit: 8}
	if _, err := b.Write([]byte("0123456789")); err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != "23456789" {
		t.Errorf("tail = %q, want 23456789", got)
	}
	if !b.truncated {
		t.Fatal("tail buffer did not record truncation")
	}
	if _, err := b.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != "56789abc" {
		t.Errorf("tail after second write = %q, want 56789abc", got)
	}
}

func TestTailBufferTracksMidLine(t *testing.T) {
	mid := &tailBuffer{limit: 8}
	_, _ = mid.Write([]byte("0123456789"))
	if !mid.truncated || !mid.midLine {
		t.Fatalf("partial-line truncation: truncated=%v midLine=%v", mid.truncated, mid.midLine)
	}
	boundary := &tailBuffer{limit: 4}
	_, _ = boundary.Write([]byte("abcd\nEFGH"))
	if !boundary.truncated || boundary.midLine {
		t.Fatalf("newline-boundary truncation: truncated=%v midLine=%v", boundary.truncated, boundary.midLine)
	}
}

func TestSanitizedTruncatedStream(t *testing.T) {
	if got := sanitizedTruncatedStream("partial\ncomplete", true, true); got != "complete" {
		t.Errorf("truncated head = %q, want complete", got)
	}
	if got := sanitizedTruncatedStream("partial\ncomplete", false, true); got != "partial complete" {
		t.Errorf("untruncated = %q", got)
	}
	if got := sanitizedTruncatedStream("partial\ncomplete", true, false); got != "partial complete" {
		t.Errorf("newline-boundary truncation = %q", got)
	}
	if got := sanitizedTruncatedStream("no newline", true, true); got != "" {
		t.Errorf("one incomplete line = %q, want empty", got)
	}
	if got := sanitizedTruncatedStream(
		"Authorization: Bearer\nabc123SECRETvalue", true, true); got != "" {
		t.Errorf("truncated stream with credential context = %q, want empty", got)
	}
}

func TestProcessOutputStaysWithinBudget(t *testing.T) {
	res := procResult{
		Stderr:     strings.Repeat("s", 1000),
		StdoutTail: strings.Repeat("t", 1000),
	}
	got := processOutput(res)
	if n := len([]rune(got)); n > maxProcessOutputRunes {
		t.Errorf("processOutput length = %d, want <=%d", n, maxProcessOutputRunes)
	}
	if !strings.Contains(got, "stderr:") || !strings.Contains(got, "stdout:") {
		t.Errorf("processOutput = %q, want both stream labels", got)
	}
	single := processOutput(procResult{StdoutTail: strings.Repeat("t", 1000)})
	if n := len([]rune(single)); n > maxProcessOutputRunes {
		t.Errorf("single-stream processOutput length = %d, want <=%d", n, maxProcessOutputRunes)
	}
}

func TestWarmCodexFailureKeepsLongStderrTail(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
head -c 20000 /dev/zero | tr '\0' 'x' >&2
echo >&2
echo "FINAL_STDERR_SENTINEL" >&2
exit 5
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil || !strings.Contains(err.Error(), "FINAL_STDERR_SENTINEL") {
		t.Fatalf("error = %v, want final stderr sentinel", err)
	}
}

func TestWarmCodexFailureIncludesBothStreamTails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
head -c 400 /dev/zero | tr '\0' 'a'
echo "STDOUT_SENTINEL"
head -c 400 /dev/zero | tr '\0' 'b' >&2
echo "STDERR_SENTINEL" >&2
exit 6
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil || !strings.Contains(err.Error(), "STDOUT_SENTINEL") ||
		!strings.Contains(err.Error(), "STDERR_SENTINEL") {
		t.Fatalf("error = %v, want both final stream sentinels", err)
	}
	if got := len([]rune(err.Error())); got > 503 {
		t.Errorf("error length = %d, want bounded detail (<=503): %q", got, err)
	}
}

func TestWarmCodexFailureRedactsANSISplitToken(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf 'sk-\033[31m1234567890abcdef\033[0m\n' >&2
exit 9
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil {
		t.Fatal("Warm succeeded, want failure")
	}
	if strings.Contains(err.Error(), "1234567890abcdef") {
		t.Fatalf("error leaked an ANSI-split token: %q", err)
	}
}

func TestWarmCodexFailureRedactsWhitespaceSplitToken(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf 'sk-\n1234567890abcdef\n' >&2
exit 3
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil {
		t.Fatal("Warm succeeded, want failure")
	}
	if strings.Contains(err.Error(), "1234567890abcdef") {
		t.Fatalf("error leaked a whitespace-split token: %q", err)
	}
}

func TestWarmCodexFailureRedactsNamespacedKeyOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf 'OPENAI_API_KEY=\n1234567890abcdef\n' >&2
exit 4
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil {
		t.Fatal("Warm succeeded, want failure")
	}
	if strings.Contains(err.Error(), "1234567890abcdef") {
		t.Fatalf("error leaked a namespaced-key value: %q", err)
	}
}

func TestWarmCodexFailureRedactsNamespacedAuthorization(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf 'HTTP_AUTHORIZATION: Basic YWJj\nZGVmZ2hpamtsbW5vcA==\n' >&2
exit 4
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil {
		t.Fatal("Warm succeeded, want failure")
	}
	if strings.Contains(err.Error(), "YWJj") || strings.Contains(err.Error(), "ZGVmZ2hpamtsbW5vcA==") {
		t.Fatalf("error leaked namespaced authorization: %q", err)
	}
}

func TestWarmCodexFailureRedactsTokenAfterEscapeBoundary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
printf 'foo\033[31msk-1234567890abcdef\n' >&2
exit 4
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil {
		t.Fatal("Warm succeeded, want failure")
	}
	if strings.Contains(err.Error(), "1234567890abcdef") {
		t.Fatalf("error leaked an escape-boundary token: %q", err)
	}
}

func TestWarmCodexFailureIncludesStdout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "codex", `#!/bin/sh
echo '{"type":"error","message":"quota exhausted"}'
exit 1
`)
	cfg := config.Default()
	cfg.Codex.Path = script
	cfg.Codex.Model = "gpt-test-mini"
	err := New(cfg, nil).Warm(context.Background(), TargetChatGPT)
	if err == nil || !strings.Contains(err.Error(), "stdout:") ||
		!strings.Contains(err.Error(), "quota exhausted") {
		t.Fatalf("error = %v, want sanitized stdout detail", err)
	}
}

func TestWarmAgyModelListFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "agy", `#!/bin/sh
if [ "$1" = "models" ]; then
  echo "models: not logged in" >&2
  exit 3
fi
exit 0
`)
	cfg := config.Default()
	cfg.Antigravity.Path = script
	err := New(cfg, nil).Warm(context.Background(), TargetAntigravityGemini)
	if err == nil || !strings.Contains(err.Error(), "agy models failed (exit 3)") {
		t.Fatalf("error = %v, want agy models failure", err)
	}
	if !strings.Contains(err.Error(), "stderr: models: not logged in") {
		t.Errorf("error missing sanitized agy models output: %q", err)
	}
}

func TestWarmAgySpaceAlignedModelsRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "agy", `#!/bin/sh
if [ "$1" = "models" ]; then
  printf 'gemini-3.8-flash-low    Gemini 3.8 Flash (Low)\n'
  exit 0
fi
exit 0
`)
	cfg := config.Default()
	cfg.Antigravity.Path = script
	err := New(cfg, nil).Warm(context.Background(), TargetAntigravityGemini)
	if err == nil || !strings.Contains(err.Error(), "no tab-separated model rows") {
		t.Fatalf("error = %v, want TSV hint", err)
	}
}

func TestWarmAgyFailureRedactsOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake CLI tests use POSIX shell scripts; run them on Linux/macOS")
	}
	fakeHome(t)
	dir := t.TempDir()
	script := writeExecutable(t, dir, "agy", `#!/bin/sh
if [ "$1" = "models" ]; then
  printf 'gemini-3.8-flash-low\tGemini 3.8 Flash (Low)\n'
  exit 0
fi
echo '{"status":"ERROR","error":"api_key=sk-1234567890abcdef rejected"}' >&2
exit 9
`)
	cfg := config.Default()
	cfg.Antigravity.Path = script
	cfg.Antigravity.GeminiModel = "gemini-3.8-flash-low"
	err := New(cfg, nil).Warm(context.Background(), TargetAntigravityGemini)
	if err == nil || !strings.Contains(err.Error(), "failed (exit 9)") {
		t.Fatalf("error = %v, want exit 9", err)
	}
	if strings.Contains(err.Error(), "sk-1234567890abcdef") {
		t.Errorf("error leaked a token: %q", err)
	}
	if !strings.Contains(err.Error(), "<redacted>") {
		t.Errorf("error missing redaction marker: %q", err)
	}
}

func TestExpandPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("path expansion test uses POSIX paths")
	}
	t.Setenv("QUOTA_TEST_DIR", "/tmp/quota-test")
	cases := map[string]string{
		"~/bin/codex":              "/home/tester/bin/codex",
		"~":                        "/home/tester",
		"$QUOTA_TEST_DIR/agy":      "/tmp/quota-test/agy",
		`%QUOTA_TEST_DIR%\agy.cmd`: `/tmp/quota-test\agy.cmd`,
		"%QUOTA_TEST_MISSING%/x":   "%QUOTA_TEST_MISSING%/x",
		"/absolute/path":           "/absolute/path",
		"plain.cmd":                "plain.cmd",
	}
	for input, want := range cases {
		if got := expandPath(input, "/home/tester"); got != want {
			t.Errorf("expandPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestValidateModelID(t *testing.T) {
	for _, id := range []string{"gpt-5.4-mini", "gemini-3.8-flash-low", "claude-sonnet-4-5", "gpt-oss-120b", "provider/model:1.0+beta"} {
		if err := validateModelID(id); err != nil {
			t.Errorf("validateModelID(%q) = %v, want nil", id, err)
		}
	}
	for _, id := range []string{"", "-leading-dash", "with space", "with\"quote", "with%percent", "with;semicolon", "line\nbreak", strings.Repeat("a", 129)} {
		if err := validateModelID(id); err == nil {
			t.Errorf("validateModelID(%q) = nil, want error", id)
		}
	}
}

func TestInvocationForWindowsBatchShim(t *testing.T) {
	args := []string{"-p", "hi", "--model", "gemini-3.8-flash-low", "--output-format", "json"}
	inv, err := invocationFor("windows", `C:\Users\Me\AppData\Roaming\npm\agy.cmd`, args, `C:\Windows\System32\cmd.exe`)
	if err != nil {
		t.Fatalf("invocationFor: %v", err)
	}
	if inv.Path != `C:\Windows\System32\cmd.exe` {
		t.Errorf("Path = %q, want cmd.exe", inv.Path)
	}
	if len(inv.Args) != 0 {
		t.Errorf("Args = %q, want none (raw command line is used)", inv.Args)
	}
	want := `"C:\Windows\System32\cmd.exe" /d /e:on /v:off /s /c ""C:\Users\Me\AppData\Roaming\npm\agy.cmd" "-p" "hi" "--model" "gemini-3.8-flash-low" "--output-format" "json""`
	if inv.RawCmdLine != want {
		t.Errorf("RawCmdLine =\n%q\nwant\n%q", inv.RawCmdLine, want)
	}
}

func TestInvocationForWindowsDirectExecutable(t *testing.T) {
	for _, extension := range []string{".exe", ".com"} {
		path := `C:\tools\codex` + extension
		inv, err := invocationFor("windows", path, []string{"exec"}, `C:\Windows\System32\cmd.exe`)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if inv.Path != path || inv.RawCmdLine != "" || len(inv.Args) != 1 {
			t.Errorf("%s: inv = %+v, want direct invocation", path, inv)
		}
	}
}

func TestInvocationForWindowsBatchVariantsAndErrors(t *testing.T) {
	for _, path := range []string{`C:\x\tool.CMD`, `C:\x\tool.bat`, `C:\x\tool.cmd.`, `C:\x\tool.cmd `} {
		inv, err := invocationFor("windows", path, []string{"a"}, "cmd.exe")
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if inv.RawCmdLine == "" {
			t.Errorf("%s: not wrapped through cmd.exe: %+v", path, inv)
		}
	}
	if _, err := invocationFor("windows", "C:\\x\\tool.cmd", []string{"a\nb"}, "cmd.exe"); err == nil {
		t.Error("newline in argument was accepted")
	}
	if _, err := invocationFor("windows", "C:\\x\\tool.cmd", []string{"a\x00b"}, "cmd.exe"); err == nil {
		t.Error("NUL in argument was accepted")
	}
}

func TestInvocationForNonWindowsIsDirect(t *testing.T) {
	inv, err := invocationFor("linux", "/usr/local/bin/codex", []string{"exec", "ok"}, "cmd.exe")
	if err != nil {
		t.Fatal(err)
	}
	if inv.Path != "/usr/local/bin/codex" || len(inv.RawCmdLine) != 0 || strings.Join(inv.Args, " ") != "exec ok" {
		t.Errorf("inv = %+v", inv)
	}
}

func TestBatchEscaping(t *testing.T) {
	if got := escapeBatchArgument(`a"b`); got != `"a""b"` {
		t.Errorf("escapeBatchArgument = %q", got)
	}
	if got := escapeBatchArgument(`100%`); got != `"100%%cd:~,%"` {
		t.Errorf("escapeBatchArgument(percent) = %q", got)
	}
	if got := escapeBatchCommand(`C:\A&B\tool.cmd`); got != `"C:\A&B\tool.cmd"` {
		t.Errorf("escapeBatchCommand = %q", got)
	}
}
