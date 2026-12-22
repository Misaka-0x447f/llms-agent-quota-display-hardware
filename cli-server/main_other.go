//go:build !windows

// Development entry point for Linux/macOS. It runs the same HTTP server and
// command engine as the Windows tray build, but without a tray, self-install,
// or autostart. Use -config to point at a temporary configuration file and
// fake CLI scripts for testing. The Windows build does not include this file.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"quota-cli-server/internal/config"
	"quota-cli-server/internal/logging"
	"quota-cli-server/internal/server"
	"quota-cli-server/internal/warmup"
)

func main() {
	configFlag := flag.String("config", "", "path to config.json (default: the per-user config directory)")
	listenFlag := flag.String("listen", "", "override listen address, for example 127.0.0.1:8787 (default: config port on 0.0.0.0)")
	logFlag := flag.String("log", "", "path to the log file (default: the per-user cache directory)")
	flag.Parse()

	paths, err := config.SystemPaths()
	if err != nil {
		fmt.Fprintln(os.Stderr, "quota-cli-server:", err)
		os.Exit(1)
	}
	configPath := paths.ConfigFile
	if *configFlag != "" {
		configPath = *configFlag
	}

	logPath := paths.LogFile
	if *logFlag != "" {
		logPath = *logFlag
	}
	logger, err := logging.Open(logPath, logging.Options{Mirror: os.Stderr})
	if err != nil {
		fmt.Fprintln(os.Stderr, "quota-cli-server: cannot open log:", err)
		os.Exit(1)
	}
	defer logger.Close()
	redirectStandardLog(logger)

	cfg, _, warnings := config.LoadOrCreate(configPath)
	for _, warning := range warnings {
		logger.Warnf("config: %s", warning)
	}
	logger.Infof("config=%s (development mode: no tray, no self-install)", configPath)

	engine := warmup.New(cfg, logger)
	srv, err := server.New(server.Options{Warmer: engine, Logger: logger, WarmupTimeout: cfg.Timeout()})
	if err != nil {
		logger.Errorf("cannot initialize HTTP server: %v", err)
		os.Exit(1)
	}

	addr := cfg.ListenAddress()
	if *listenFlag != "" {
		addr = *listenFlag
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		logger.Errorf("cannot listen on %s: %v", addr, err)
		os.Exit(1)
	}
	logger.Infof("HTTP server listening on %s", ln.Addr())

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case <-ctx.Done():
		logger.Infof("shutdown requested")
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Errorf("HTTP server stopped: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warnf("HTTP server shutdown: %v", err)
		_ = srv.Close()
	}
	logger.Infof("quota-cli-server stopped")
}
