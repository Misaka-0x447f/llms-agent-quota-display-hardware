package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, ConfigFileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.Port != 8787 {
		t.Errorf("Port = %d, want 8787", cfg.Port)
	}
	if cfg.CommandTimeoutSeconds != 180 {
		t.Errorf("CommandTimeoutSeconds = %d, want 180", cfg.CommandTimeoutSeconds)
	}
	if cfg.Timeout() != 180*time.Second {
		t.Errorf("Timeout = %v, want 180s", cfg.Timeout())
	}
	if cfg.ListenAddress() != "0.0.0.0:8787" {
		t.Errorf("ListenAddress = %q", cfg.ListenAddress())
	}
}

func TestLoadConfigRejectsOversizedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxConfigBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	cfg, created, warnings := LoadOrCreate(path)
	if created {
		t.Error("oversized config should not be created")
	}
	if cfg != Default() {
		t.Errorf("cfg = %+v, want defaults", cfg)
	}
	if len(warnings) == 0 || !strings.Contains(strings.Join(warnings, " "), "larger than") {
		t.Errorf("warnings = %v, want oversized warning", warnings)
	}
}

func TestLoadOrCreateMissingWritesTemplate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", ConfigFileName)
	cfg, created, warnings := LoadOrCreate(path)
	if !created {
		t.Fatal("created = false, want true for a missing file")
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if cfg != Default() {
		t.Errorf("cfg = %+v, want defaults %+v", cfg, Default())
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("template was not written: %v", err)
	}
	for _, want := range []string{`"port": 8787`, `"gemini_model"`, `"three_party_model"`, `"command_timeout_seconds": 180`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("template missing %q:\n%s", want, data)
		}
	}

	cfg2, created2, warnings2 := LoadOrCreate(path)
	if created2 {
		t.Error("second load reported created = true")
	}
	if len(warnings2) != 0 {
		t.Errorf("second load warnings: %v", warnings2)
	}
	if cfg2 != Default() {
		t.Errorf("second load cfg = %+v, want defaults", cfg2)
	}
}

func TestPartialConfigUsesDefaultsForMissingFields(t *testing.T) {
	path := writeConfig(t, `{"port": 9000, "codex": {"model": "gpt-test"}}`)
	cfg, created, warnings := LoadOrCreate(path)
	if created {
		t.Error("created = true for an existing file")
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if cfg.Port != 9000 {
		t.Errorf("Port = %d, want 9000", cfg.Port)
	}
	if cfg.CommandTimeoutSeconds != 180 {
		t.Errorf("CommandTimeoutSeconds = %d, want default 180", cfg.CommandTimeoutSeconds)
	}
	if cfg.Workdir != "" {
		t.Errorf("Workdir = %q, want empty", cfg.Workdir)
	}
	if cfg.Codex.Path != "" || cfg.Codex.Model != "gpt-test" {
		t.Errorf("Codex = %+v", cfg.Codex)
	}
	if cfg.Antigravity != (AntigravityConfig{}) {
		t.Errorf("Antigravity = %+v, want zero", cfg.Antigravity)
	}
}

func TestFullConfig(t *testing.T) {
	path := writeConfig(t, `{
	  "port": 9999,
	  "codex": {"path": " C:\\tools\\codex.exe ", "model": " gpt-5-mini "},
	  "antigravity": {"path": "C:\\tools\\agy.cmd", "gemini_model": "gemini-x", "three_party_model": "claude-x"},
	  "workdir": " C:\\work ",
	  "command_timeout_seconds": 30
	}`)
	cfg, _, warnings := LoadOrCreate(path)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if cfg.Port != 9999 || cfg.CommandTimeoutSeconds != 30 || cfg.Workdir != `C:\work` {
		t.Errorf("top-level fields = %+v", cfg)
	}
	if cfg.Codex.Path != `C:\tools\codex.exe` || cfg.Codex.Model != "gpt-5-mini" {
		t.Errorf("Codex = %+v", cfg.Codex)
	}
	want := AntigravityConfig{Path: `C:\tools\agy.cmd`, GeminiModel: "gemini-x", ThreePartyModel: "claude-x"}
	if cfg.Antigravity != want {
		t.Errorf("Antigravity = %+v, want %+v", cfg.Antigravity, want)
	}
	if cfg.Timeout() != 30*time.Second {
		t.Errorf("Timeout = %v", cfg.Timeout())
	}
}

func TestBadJSONFallsBackToDefaultsAndKeepsFile(t *testing.T) {
	bad := `{"port": 9000, "codex": {` // truncated
	path := writeConfig(t, bad)
	cfg, created, warnings := LoadOrCreate(path)
	if created {
		t.Error("created = true for an existing broken file")
	}
	if cfg != Default() {
		t.Errorf("cfg = %+v, want defaults", cfg)
	}
	if len(warnings) == 0 {
		t.Fatal("expected a warning for bad JSON")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != bad {
		t.Errorf("broken config was modified: %q", data)
	}
}

func TestNonObjectAndEmptyConfigs(t *testing.T) {
	cases := map[string]string{
		"empty":      "",
		"whitespace": " \n\t ",
		"array":      `[{"port": 9000}]`,
		"null":       `null`,
		"scalar":     `42`,
		"trailing":   `{"port": 9000} extra`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeConfig(t, content)
			cfg, _, warnings := LoadOrCreate(path)
			if cfg != Default() {
				t.Errorf("cfg = %+v, want defaults", cfg)
			}
			if len(warnings) == 0 {
				t.Error("expected a warning")
			}
		})
	}
}

func TestWrongFieldTypeFallsBackToDefaults(t *testing.T) {
	path := writeConfig(t, `{"port": "8787"}`)
	cfg, _, warnings := LoadOrCreate(path)
	if cfg != Default() {
		t.Errorf("cfg = %+v, want defaults", cfg)
	}
	if len(warnings) == 0 {
		t.Error("expected a warning")
	}
}

func TestInvalidRangesFallBackToDefaults(t *testing.T) {
	for _, content := range []string{
		`{"port": 0}`,
		`{"port": 70000}`,
		`{"port": -1}`,
	} {
		path := writeConfig(t, content)
		cfg, _, warnings := LoadOrCreate(path)
		if cfg.Port != DefaultPort {
			t.Errorf("%s: Port = %d, want default", content, cfg.Port)
		}
		if len(warnings) == 0 {
			t.Errorf("%s: expected a warning", content)
		}
	}
	for _, content := range []string{
		`{"command_timeout_seconds": 0}`,
		`{"command_timeout_seconds": -5}`,
		`{"command_timeout_seconds": 1000000}`,
	} {
		path := writeConfig(t, content)
		cfg, _, warnings := LoadOrCreate(path)
		if cfg.CommandTimeoutSeconds != DefaultCommandTimeoutSeconds {
			t.Errorf("%s: timeout = %d, want default", content, cfg.CommandTimeoutSeconds)
		}
		if len(warnings) == 0 {
			t.Errorf("%s: expected a warning", content)
		}
	}
}

func TestUnknownFieldsAreIgnored(t *testing.T) {
	path := writeConfig(t, `{"future_option": true, "port": 9001}`)
	cfg, _, warnings := LoadOrCreate(path)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if cfg.Port != 9001 {
		t.Errorf("Port = %d, want 9001", cfg.Port)
	}
}

func TestTimeoutFallbackForZeroValue(t *testing.T) {
	var cfg Config
	if cfg.Timeout() != 180*time.Second {
		t.Errorf("zero Config Timeout = %v, want 180s", cfg.Timeout())
	}
	if cfg.ListenAddress() != "0.0.0.0:8787" {
		t.Errorf("zero Config ListenAddress = %q", cfg.ListenAddress())
	}
}

func TestSystemPaths(t *testing.T) {
	paths, err := SystemPaths()
	if err != nil {
		t.Skipf("cannot determine system paths in this environment: %v", err)
	}
	if filepath.Base(paths.ConfigFile) != ConfigFileName || !strings.Contains(paths.ConfigFile, AppName) {
		t.Errorf("ConfigFile = %q", paths.ConfigFile)
	}
	if filepath.Base(paths.LogFile) != LogFileName || !strings.Contains(paths.LogFile, AppName) {
		t.Errorf("LogFile = %q", paths.LogFile)
	}
}
