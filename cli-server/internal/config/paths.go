package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// SystemPaths are the per-user locations used outside tests.
type Paths struct {
	ConfigDir  string
	ConfigFile string
	LogDir     string
	LogFile    string
}

// SystemPaths resolves the per-user config and log locations. On Windows
// os.UserConfigDir is %APPDATA% and os.UserCacheDir is %LOCALAPPDATA%, so
// ConfigFile is %APPDATA%\QuotaCliServer\config.json and LogFile is
// %LOCALAPPDATA%\QuotaCliServer\logs\server.log. On other systems it uses
// the same os functions for development builds.
func SystemPaths() (Paths, error) {
	configBase, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, fmt.Errorf("cannot determine user config directory: %w", err)
	}
	cacheBase, err := os.UserCacheDir()
	if err != nil {
		return Paths{}, fmt.Errorf("cannot determine user cache directory: %w", err)
	}
	configDir := filepath.Join(configBase, AppName)
	logDir := filepath.Join(cacheBase, AppName, LogDirName)
	return Paths{
		ConfigDir:  configDir,
		ConfigFile: filepath.Join(configDir, ConfigFileName),
		LogDir:     logDir,
		LogFile:    filepath.Join(logDir, LogFileName),
	}, nil
}
