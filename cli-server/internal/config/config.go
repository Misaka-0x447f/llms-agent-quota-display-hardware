// Package config loads the optional JSON configuration of the Quota CLI
// Server. Missing files, missing fields, and malformed files never prevent
// the server from starting: defaults are used and a warning is reported.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// AppName is the directory name below the user's config and cache
	// directories. It is also the value name used for the Run key.
	AppName = "QuotaCliServer"

	ConfigFileName = "config.json"
	LogDirName     = "logs"
	LogFileName    = "server.log"

	DefaultPort                  = 8787
	DefaultCommandTimeoutSeconds = 180

	// MinCommandTimeoutSeconds and MaxCommandTimeoutSeconds bound the
	// command timeout accepted from the configuration file.
	MinCommandTimeoutSeconds = 1
	MaxCommandTimeoutSeconds = 24 * 60 * 60

	// maxConfigBytes protects against accidentally pointing the server at a
	// huge file. Real configurations are a few hundred bytes.
	maxConfigBytes = 1 << 20
)

// CodexConfig overrides how the Codex CLI is invoked.
type CodexConfig struct {
	Path  string `json:"path"`
	Model string `json:"model"`
}

// AntigravityConfig overrides how the agy CLI is invoked. GeminiModel is
// used for the Gemini quota pool, ThreePartyModel for the Claude/GPT pool.
type AntigravityConfig struct {
	Path            string `json:"path"`
	GeminiModel     string `json:"gemini_model"`
	ThreePartyModel string `json:"three_party_model"`
}

// Config mirrors %APPDATA%\QuotaCliServer\config.json. Empty strings mean
// "auto-detect" and zero values mean "use the default".
type Config struct {
	Port                  int               `json:"port"`
	Codex                 CodexConfig       `json:"codex"`
	Antigravity           AntigravityConfig `json:"antigravity"`
	Workdir               string            `json:"workdir"`
	CommandTimeoutSeconds int               `json:"command_timeout_seconds"`
}

// Default returns the configuration used when no fields are configured.
func Default() Config {
	return Config{
		Port:                  DefaultPort,
		CommandTimeoutSeconds: DefaultCommandTimeoutSeconds,
	}
}

// Timeout returns the command timeout, falling back to the default for an
// un-normalized Config.
func (c Config) Timeout() time.Duration {
	seconds := c.CommandTimeoutSeconds
	if seconds <= 0 {
		seconds = DefaultCommandTimeoutSeconds
	}
	return time.Duration(seconds) * time.Second
}

// ListenAddress is the TCP address the HTTP server binds to. The device
// reaches it through the machine's LAN IPv4 address.
func (c Config) ListenAddress() string {
	port := c.Port
	if port <= 0 || port > 65535 {
		port = DefaultPort
	}
	return "0.0.0.0:" + strconv.Itoa(port)
}

// LoadOrCreate reads path. When the file does not exist, a default template
// is written so the user has something to edit. A malformed file is left
// untouched and defaults are returned. Warnings are meant for the log; they
// never contain the file content.
func LoadOrCreate(path string) (cfg Config, created bool, warnings []string) {
	cfg = Default()

	// Check the size before allocating; the LimitReader below also bounds a file
	// that grows between the stat and the read.
	if info, statErr := os.Stat(path); statErr == nil && info.Mode().IsRegular() &&
		info.Size() > maxConfigBytes {
		warnings = append(warnings, fmt.Sprintf("config %s is larger than %d bytes; using defaults", path, maxConfigBytes))
		return cfg, false, warnings
	}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		if mkErr := os.MkdirAll(filepath.Dir(path), 0o700); mkErr != nil {
			warnings = append(warnings, fmt.Sprintf("cannot create config directory %s: %v; using defaults", filepath.Dir(path), mkErr))
			return cfg, false, warnings
		}
		template, tmplErr := templateJSON()
		if tmplErr != nil {
			warnings = append(warnings, fmt.Sprintf("cannot render default config template: %v; using defaults", tmplErr))
			return cfg, false, warnings
		}
		if writeErr := os.WriteFile(path, template, 0o600); writeErr != nil {
			warnings = append(warnings, fmt.Sprintf("cannot write default config template %s: %v; using defaults", path, writeErr))
			return cfg, false, warnings
		}
		return cfg, true, nil
	}
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("cannot read config %s: %v; using defaults", path, err))
		return cfg, false, warnings
	}
	defer file.Close()
	data, readErr := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if readErr != nil {
		warnings = append(warnings, fmt.Sprintf("cannot read config %s: %v; using defaults", path, readErr))
		return cfg, false, warnings
	}
	if len(data) > maxConfigBytes {
		warnings = append(warnings, fmt.Sprintf("config %s is larger than %d bytes; using defaults", path, maxConfigBytes))
		return cfg, false, warnings
	}

	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		warnings = append(warnings, fmt.Sprintf("config %s is empty; using defaults", path))
		return cfg, false, warnings
	}
	if trimmed[0] != '{' {
		warnings = append(warnings, fmt.Sprintf("config %s is not a JSON object; using defaults", path))
		return cfg, false, warnings
	}

	parsed := Default()
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		warnings = append(warnings, fmt.Sprintf("config %s is not valid JSON (%v); using defaults", path, err))
		return cfg, false, warnings
	}

	normalized, validationWarnings := normalize(parsed)
	warnings = append(warnings, validationWarnings...)
	return normalized, false, warnings
}

// normalize trims strings and replaces out-of-range numbers with defaults.
func normalize(c Config) (Config, []string) {
	var warnings []string

	c.Codex.Path = strings.TrimSpace(c.Codex.Path)
	c.Codex.Model = strings.TrimSpace(c.Codex.Model)
	c.Antigravity.Path = strings.TrimSpace(c.Antigravity.Path)
	c.Antigravity.GeminiModel = strings.TrimSpace(c.Antigravity.GeminiModel)
	c.Antigravity.ThreePartyModel = strings.TrimSpace(c.Antigravity.ThreePartyModel)
	c.Workdir = strings.TrimSpace(c.Workdir)

	if c.Port < 1 || c.Port > 65535 {
		warnings = append(warnings, fmt.Sprintf("config port %d is out of range 1-65535; using %d", c.Port, DefaultPort))
		c.Port = DefaultPort
	}
	if c.CommandTimeoutSeconds < MinCommandTimeoutSeconds || c.CommandTimeoutSeconds > MaxCommandTimeoutSeconds {
		warnings = append(warnings, fmt.Sprintf("config command_timeout_seconds %d is out of range %d-%d; using %d", c.CommandTimeoutSeconds, MinCommandTimeoutSeconds, MaxCommandTimeoutSeconds, DefaultCommandTimeoutSeconds))
		c.CommandTimeoutSeconds = DefaultCommandTimeoutSeconds
	}
	return c, warnings
}

func templateJSON() ([]byte, error) {
	data, err := json.MarshalIndent(Default(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
