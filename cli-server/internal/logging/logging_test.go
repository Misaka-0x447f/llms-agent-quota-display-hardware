package logging

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRedact(t *testing.T) {
	secrets := []string{
		"abc123SECRETvalue",
		"sk-1234567890abcdef",
		"supersecretvalue",
		"abcd1234efgh",
		"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijklmnop",
		"AIzaSyD-1234567890abcdefghijklmnopqrstuv",
		"ghp_1234567890abcdefghijklmnopqrstuv",
	}
	inputs := []string{
		"Authorization: Bearer abc123SECRETvalue",
		`{"authorization":"Bearer abc123SECRETvalue"}`,
		"stderr: sk-1234567890abcdef is bad",
		`{"token": "supersecretvalue"}`,
		"refresh_token=abcd1234efgh&client_id=x",
		"Cookie: sessionid=abcd1234efgh",
		"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijklmnop",
		"key AIzaSyD-1234567890abcdefghijklmnopqrstuv used",
		"github token ghp_1234567890abcdefghijklmnopqrstuv",
		"set-cookie: sessionid=abcd1234efgh; Path=/",
	}
	for _, input := range inputs {
		got := Redact(input)
		for _, secret := range secrets {
			if strings.Contains(got, secret) {
				t.Errorf("Redact(%q) leaked %q in %q", input, secret, got)
			}
		}
	}
}

func TestRedactLeavesOrdinaryLogLinesAlone(t *testing.T) {
	lines := []string{
		"warmup target=chatgpt result=ok exit_code=0 duration=1.2s",
		`{"model":"gpt-5.4-mini","status":"SUCCESS"}`,
		"config /home/user/.config/QuotaCliServer/config.json is not valid JSON",
		"no quota token configured here",
	}
	for _, line := range lines {
		if got := Redact(line); got != line {
			t.Errorf("Redact(%q) = %q, want unchanged", line, got)
		}
	}
}

func TestSanitize(t *testing.T) {
	got := Sanitize("line one\nAuthorization: Bearer abc123SECRETvalue\r\nline three", 0)
	if strings.Contains(got, "\n") || strings.Contains(got, "\r") {
		t.Errorf("Sanitize kept a newline: %q", got)
	}
	if strings.Contains(got, "abc123SECRETvalue") {
		t.Errorf("Sanitize leaked a secret: %q", got)
	}
	if got != "line one <redacted>" {
		t.Errorf("Sanitize = %q", got)
	}

	long := Sanitize("你好世界这是很长的内容", 4)
	if long != "你好世界..." {
		t.Errorf("Sanitize truncation = %q", long)
	}
}

func TestSanitizeStripsANSIAndControls(t *testing.T) {
	got := Sanitize("before \x1b[31mred\x1b[0m\x00 after", 0)
	if got != "before red after" {
		t.Errorf("Sanitize ANSI/control = %q", got)
	}
	osc := Sanitize("a\x1b]0;title\x07b", 0)
	if osc != "a b" {
		t.Errorf("Sanitize OSC = %q", osc)
	}
}

func TestSanitizeRedactsTokensSplitByWhitespace(t *testing.T) {
	inputs := []string{
		"prefix sk-\n1234567890abcdef suffix",
		"prefix sk-\t1234567890abcdef suffix",
		"prefix sk-\r\n1234567890abcdef suffix",
		"prefix sk- 1234567890abcdef suffix",
		"Bearer abc\n1234567890abcdef suffix",
		"api_key\n=\n1234567890abcdef",
		"api key: 1234567890abcdef",
	}
	for _, input := range inputs {
		got := Sanitize(input, 0)
		if strings.Contains(got, "1234567890abcdef") || strings.Contains(got, "1234567890abcde") {
			t.Errorf("Sanitize(%q) leaked whitespace-split credential: %q", input, got)
		}
	}
}

func TestSanitizeRedactsTokenAfterWordWithEscape(t *testing.T) {
	inputs := []string{
		"foo\x1b[31msk-1234567890abcdef",
		"foo\x00sk-1234567890abcdef",
		"foo\x1b[31mBearer abc123SECRETvalue",
	}
	for _, input := range inputs {
		got := Sanitize(input, 0)
		if strings.Contains(got, "1234567890abcdef") || strings.Contains(got, "abc123SECRETvalue") {
			t.Errorf("Sanitize(%q) leaked token after escape boundary: %q", input, got)
		}
	}
}

func TestSanitizeRedactsNamespacedKeys(t *testing.T) {
	inputs := []string{
		"OPENAI_API_KEY=\n1234567890abcdef",
		"GITHUB_TOKEN: 1234567890abcdef",
		"CLIENT_SECRET = 1234567890abcdef",
		"HTTP_AUTHORIZATION: Basic YWJj\nZGVmZ2hpamtsbW5vcA==",
		`"Authorization": "Basic YWJj\nZGVmZ2hpamtsbW5vcA=="`,
	}
	for _, input := range inputs {
		got := Sanitize(input, 0)
		if strings.Contains(got, "1234567890abcdef") ||
			strings.Contains(got, "YWJj") || strings.Contains(got, "ZGVmZ2hpamtsbW5vcA==") {
			t.Errorf("Sanitize(%q) leaked namespaced-key value: %q", input, got)
		}
	}
}

func TestSanitizeFindsLaterTokenAfterWordCandidate(t *testing.T) {
	got := Sanitize("task-12345678 prefix sk-\n1234567890abcdef", 0)
	if strings.Contains(got, "1234567890abcdef") {
		t.Errorf("Sanitize swallowed later token after a word candidate: %q", got)
	}
}

func TestSanitizeKeepsOrdinaryAuthorizationText(t *testing.T) {
	if got := Sanitize("authorization required", 0); got != "authorization required" {
		t.Errorf("Sanitize changed ordinary text: %q", got)
	}
}

func TestSanitizeConservativelyRedactsLabelLikeText(t *testing.T) {
	for _, input := range []string{
		"authorization: required",
		"token: expired",
		"password: incorrect",
	} {
		if got := Sanitize(input, 0); !strings.Contains(got, "<redacted>") {
			t.Errorf("Sanitize(%q) = %q, want conservative redaction", input, got)
		}
	}
}

func TestSanitizeRedactsTokensSplitByANSIOrControls(t *testing.T) {
	inputs := []string{
		"Bearer \x1b[31mabc123SECRETvalue\x1b[0m",
		"prefix sk-\x1b[31m1234567890abcdef\x1b[0m suffix",
		"sk-\x001234567890abcdef",
	}
	for _, input := range inputs {
		got := Sanitize(input, 0)
		if strings.Contains(got, "abc123SECRETvalue") || strings.Contains(got, "1234567890abcdef") {
			t.Errorf("Sanitize(%q) leaked split credential: %q", input, got)
		}
	}
}

func TestLoggerWritesFormattedRedactedLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logs", "server.log")
	var mirror bytes.Buffer
	logger, err := Open(path, Options{Mirror: &mirror})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	logger.now = func() time.Time { return time.Date(2026, 12, 20, 17, 30, 0, 123000000, time.UTC) }
	logger.Infof("warmup target=%s result=ok\nfake level=ERROR Authorization: Bearer sk-1234567890abcdef", "chatgpt")
	logger.Warnf("config fallback")
	logger.Errorf("warmup failed exit_code=7")
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// After Close the file is flushed; calls must not panic and only mirror.
	logger.Infof("after close")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("file has %d lines, want 3:\n%s", len(lines), content)
	}
	if !strings.HasPrefix(lines[0], "2026-12-20T17:30:00.123Z INFO ") {
		t.Errorf("line prefix = %q", lines[0])
	}
	if strings.Contains(content, "sk-1234567890abcdef") {
		t.Errorf("log leaked a secret:\n%s", content)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "2026-12-20T17:30:00.123Z ") {
			t.Errorf("line does not start with a timestamp (newline injection?): %q", line)
		}
	}
	if !strings.Contains(lines[1], "WARN config fallback") {
		t.Errorf("warning line = %q", lines[1])
	}
	if !strings.Contains(lines[2], "ERROR warmup failed exit_code=7") {
		t.Errorf("error line = %q", lines[2])
	}
	if !strings.Contains(mirror.String(), "after close") {
		t.Errorf("mirror does not receive post-close lines: %q", mirror.String())
	}
}

func TestLoggerRotatesAndBoundsFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.log")
	logger, err := Open(path, Options{MaxBytes: 400, MaxBackups: 2})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for i := 0; i < 40; i++ {
		logger.Infof("message-%02d %s", i, strings.Repeat("x", 60))
	}
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	for _, name := range []string{"server.log", "server.log.1", "server.log.2"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "server.log.3")); !os.IsNotExist(err) {
		t.Errorf("server.log.3 should not exist, err=%v", err)
	}
	for _, name := range []string{"server.log", "server.log.1", "server.log.2"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if info.Size() > 1000 {
			t.Errorf("%s is %d bytes, rotation is not bounding size", name, info.Size())
		}
	}
	all, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(all), "message-39") {
		t.Errorf("latest message missing from active log")
	}
}

func TestNilLoggerIsSafe(t *testing.T) {
	var logger *Logger
	logger.Infof("discard")
	logger.Warnf("discard")
	logger.Errorf("discard")
	if err := logger.Close(); err != nil {
		t.Errorf("nil Close = %v", err)
	}
}

func TestOpenErrorWhenPathIsDirectory(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(dir, Options{}); err == nil {
		t.Fatal("Open(directory) succeeded, want error")
	}
}

func TestOpenDeferredRecoversFromInitialOpenFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.log")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatalf("occupy log path: %v", err)
	}
	logger := OpenDeferred(path, Options{})
	if logger == nil {
		t.Fatal("OpenDeferred returned nil")
	}
	if logger.file != nil {
		t.Fatal("initial open should have failed")
	}
	if logger.nextOpenAttempt.IsZero() {
		t.Error("initial failure should set the retry throttle")
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("restore log path: %v", err)
	}
	logger.nextOpenAttempt = time.Time{}
	logger.Infof("after initial failure recovered")
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "after initial failure recovered") {
		t.Errorf("log did not recover from initial open failure: %q", data)
	}
}

func TestLoggerRotationFailureBacksOff(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.log")
	// Non-empty directories at .1 and .2 make every rename in the rotation fail.
	for _, name := range []string{path + ".1", path + ".2"} {
		if err := os.Mkdir(name, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(name, "keep"), []byte("x"), 0o600); err != nil {
			t.Fatalf("populate %s: %v", name, err)
		}
	}
	logger, err := Open(path, Options{MaxBytes: 64, MaxBackups: 2})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer logger.Close()
	logger.Infof("first %s", strings.Repeat("x", 80))
	logger.Infof("second %s", strings.Repeat("y", 80))
	if logger.rotationFailedUntil.IsZero() {
		t.Error("rotation failure should set the retry backoff")
	}
}

func TestLoggerArchiveRenameFailureBacksOffAndKeepsWriting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.log")
	if err := os.WriteFile(path+".1", []byte("old"), 0o600); err != nil {
		t.Fatalf("write .1: %v", err)
	}
	original := renameFile
	defer func() { renameFile = original }()
	renameFile = func(old, new string) error {
		if strings.HasSuffix(old, ".1") {
			return errors.New("injected rename failure")
		}
		return os.Rename(old, new)
	}
	logger, err := Open(path, Options{MaxBytes: 64, MaxBackups: 3})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer logger.Close()
	logger.Infof("first %s", strings.Repeat("x", 80))
	logger.Infof("second %s", strings.Repeat("y", 80))
	if logger.rotationFailedUntil.IsZero() {
		t.Error("archive rename failure should set the retry backoff")
	}
	if _, err := os.Stat(path + ".2"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("move continued after archive failure: .2 stat err=%v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "second") {
		t.Errorf("active log did not keep writing after archive failure: %q", data)
	}
}

func TestLoggerRecoversAfterTransientOpenFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.log")
	logger, err := Open(path, Options{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := logger.file.Close(); err != nil {
		t.Fatalf("close active file: %v", err)
	}
	logger.file = nil
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove log path: %v", err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatalf("occupy log path with a directory: %v", err)
	}
	logger.Infof("while path is broken")
	if logger.nextOpenAttempt.IsZero() {
		t.Errorf("failed reopen should set the retry throttle")
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("restore log path: %v", err)
	}
	logger.nextOpenAttempt = time.Time{} // avoid sleeping in the test
	logger.Infof("after path restored")
	if err := logger.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(data), "after path restored") {
		t.Errorf("log did not recover after open failure: %q", data)
	}
}

func TestReopenAfterExternalTruncate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.log")
	logger, err := Open(path, Options{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer logger.Close()
	logger.Infof("hello")
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	logger.Infof("after")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// O_APPEND writes at the current end, which is 0 after truncation.
	if !strings.Contains(string(data), "after") {
		t.Errorf("truncated file does not contain new line: %q", data)
	}
}
