//go:build windows

package main

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"

	"quota-cli-server/internal/config"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// ensureAutostart writes (or refreshes) the current-user Run entry. HKCU does
// not need administrator rights. The value is the quoted absolute path of the
// installed executable; Run entries are started at interactive logon.
func ensureAutostart(exePath string) error {
	if exePath == "" {
		return fmt.Errorf("empty executable path")
	}
	if strings.ContainsAny(exePath, "\"\r\n\x00") {
		return fmt.Errorf("executable path contains characters that cannot be placed in a Run value")
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open HKCU\\%s: %w", runKeyPath, err)
	}
	defer key.Close()
	if err := key.SetStringValue(config.AppName, `"`+exePath+`"`); err != nil {
		return fmt.Errorf("set Run value %s: %w", config.AppName, err)
	}
	return nil
}
