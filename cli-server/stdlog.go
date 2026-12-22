package main

import (
	"log"
	"strings"

	"quota-cli-server/internal/logging"
)

// stdLogWriter sends the standard library's log output (including systray's
// internal errors) into the server log. On Windows there is no stderr to see.
type stdLogWriter struct {
	logger *logging.Logger
}

func (w stdLogWriter) Write(p []byte) (int, error) {
	if message := strings.TrimSpace(string(p)); message != "" {
		w.logger.Warnf("go log: %s", message)
	}
	return len(p), nil
}

func redirectStandardLog(logger *logging.Logger) {
	log.SetFlags(0)
	log.SetOutput(stdLogWriter{logger: logger})
}
