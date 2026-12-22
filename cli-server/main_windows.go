//go:build windows

// quota-cli-server is a single self-installing Windows tray executable. Its
// first run copies itself into %LOCALAPPDATA%\Programs\QuotaCliServer, adds a
// current-user Run entry, and starts the installed copy. The installed copy
// runs only a tray icon and an HTTP listener; there is no console, installer
// wizard, or main window.
package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"quota-cli-server/internal/config"
	"quota-cli-server/internal/logging"
	"quota-cli-server/internal/server"
	"quota-cli-server/internal/warmup"
)

const serverExeName = "quota-cli-server.exe"

func main() {
	self, err := os.Executable()
	if err != nil {
		showErrorBox("启动失败", "无法确定程序自身的路径：\n"+err.Error())
		return
	}
	if abs, absErr := filepath.Abs(self); absErr == nil {
		self = abs
	}

	paths, err := config.SystemPaths()
	if err != nil {
		showErrorBox("启动失败", "无法确定用户配置目录：\n"+err.Error())
		return
	}

	// A transient log-open failure must not keep the tray service down. The
	// logger retries on later writes; config/install errors still show a box.
	logger := logging.OpenDeferred(paths.LogFile, logging.Options{})
	defer logger.Close()

	// Route the standard library's log output (including systray's internal
	// errors) into our log file; a windowsgui process has no stderr to show.
	redirectStandardLog(logger)

	installPath, err := installedExePath()
	if err != nil {
		logger.Errorf("cannot determine install path: %v", err)
		showErrorBox("启动失败", "无法确定安装目录：\n"+err.Error())
		return
	}

	instance, already, err := acquireInstanceMutex()
	if err != nil {
		logger.Errorf("single-instance mutex failed: %v", err)
		showErrorBox("启动失败", "无法创建单实例锁：\n"+err.Error())
		return
	}
	if instance != nil {
		defer instance.Release()
	}

	if sameFile(self, installPath) {
		if already {
			logger.Infof("another instance is already running; exiting self=%s", self)
			return
		}
		if err := ensureAutostart(installPath); err != nil {
			logger.Errorf("cannot update autostart entry: %v", err)
		}
		logger.Infof("startup self=%s config=%s log=%s", self, paths.ConfigFile, paths.LogFile)
		runTray(paths, logger)
		logger.Infof("quota-cli-server stopped")
		return
	}

	// Running from somewhere other than the install path (for example the
	// Downloads folder). If an installed instance already owns the mutex,
	// hand over to it instead of trying to replace a running executable.
	if already {
		if !fileExists(installPath) {
			waitForFile(installPath, 2*time.Second)
		}
		if fileExists(installPath) {
			logger.Infof("another instance holds the lock; starting installed copy at %s", installPath)
			if err := launchInstalled(installPath); err != nil {
				logger.Errorf("cannot launch installed copy: %v", err)
				showErrorBox("启动失败", "已有 QuotaCliServer 在运行，但无法启动已安装副本：\n"+err.Error())
			}
			return
		}
		logger.Errorf("instance mutex is held but %s is missing", installPath)
		showErrorBox("启动失败", "已有 QuotaCliServer 实例在运行，但安装目录中缺少程序文件。\n请先从托盘退出，再重新运行本程序。")
		return
	}

	if err := installSelf(self, installPath); err != nil {
		logger.Errorf("self-install failed: %v", err)
		showErrorBox("安装失败", "无法把程序复制到安装目录：\n"+installPath+"\n\n"+err.Error())
		return
	}
	autostartErr := ensureAutostart(installPath)
	if autostartErr != nil {
		logger.Errorf("cannot write autostart entry: %v", autostartErr)
	}
	// The installed copy needs the single-instance mutex, so let go of it
	// before starting that process.
	instance.Release()
	if err := launchInstalled(installPath); err != nil {
		logger.Errorf("cannot launch installed copy: %v", err)
		showErrorBox("安装失败", "程序已复制到安装目录，但无法启动：\n"+err.Error())
		return
	}
	logger.Infof("installed self to %s and launched it", installPath)
	if autostartErr != nil {
		showWarningBox("开机启动设置失败", "程序已安装并启动，但无法写入当前用户的登录启动项：\n"+autostartErr.Error()+"\n\n之后重新运行本程序会再次尝试。")
	}
}

func runTray(paths config.Paths, logger *logging.Logger) {
	cfg, _, warnings := config.LoadOrCreate(paths.ConfigFile)
	for _, warning := range warnings {
		logger.Warnf("config: %s", warning)
	}
	logger.Infof("config=%s port=%d command_timeout=%s", paths.ConfigFile, cfg.Port, cfg.Timeout())

	engine := warmup.New(cfg, logger)
	srv, err := server.New(server.Options{Warmer: engine, Logger: logger, WarmupTimeout: cfg.Timeout()})
	if err != nil {
		logger.Errorf("cannot initialize HTTP server: %v", err)
		showErrorBox("启动失败", "无法初始化 HTTP 服务：\n"+err.Error())
		return
	}

	addr := cfg.ListenAddress()
	var listenErr error
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		listenErr = err
		logger.Errorf("cannot listen on %s: %v", addr, err)
	} else {
		logger.Infof("HTTP server listening on %s", addr)
		go func() {
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Errorf("HTTP server stopped: %v", err)
			}
		}()
	}

	runTrayUI(trayConfig{
		config:    cfg,
		paths:     paths,
		logger:    logger,
		server:    srv,
		listenErr: listenErr,
	})
}

func installedExePath() (string, error) {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		var err error
		base, err = os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("LOCALAPPDATA is not available: %w", err)
		}
	}
	return filepath.Join(base, "Programs", "QuotaCliServer", serverExeName), nil
}

func sameFile(a, b string) bool {
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	if aerr == nil && berr == nil {
		return os.SameFile(ai, bi)
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func waitForFile(path string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if fileExists(path) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// installSelf copies the running executable to target via a temporary file in
// the same directory, so an interrupted copy never leaves a truncated exe in
// place.
func installSelf(self, target string) error {
	if sameFile(self, target) {
		return nil
	}
	source, err := os.Open(self)
	if err != nil {
		return fmt.Errorf("open running executable: %w", err)
	}
	defer source.Close()

	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create install directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".quota-cli-server-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		_ = temp.Close()
		if cleanup {
			_ = os.Remove(tempName)
		}
	}()

	if _, err := io.Copy(temp, source); err != nil {
		return fmt.Errorf("copy executable: %w", err)
	}
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("sync copied executable: %w", err)
	}
	_ = temp.Chmod(0o755)
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close copied executable: %w", err)
	}
	// MoveFileEx(REPLACE_EXISTING) replaces the old copy in one step. The
	// single-instance mutex guarantees that copy is not running.
	if err := windows.Rename(tempName, target); err != nil {
		return fmt.Errorf("move copied executable into place: %w", err)
	}
	cleanup = false
	return nil
}

func launchInstalled(path string) error {
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
