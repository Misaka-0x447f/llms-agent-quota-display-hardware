//go:build windows

package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"time"

	"fyne.io/systray"

	"quota-cli-server/internal/config"
	"quota-cli-server/internal/logging"
	"quota-cli-server/internal/netaddr"
	"quota-cli-server/internal/server"
)

//go:embed assets/icon.ico
var trayIcon []byte

type trayConfig struct {
	config    config.Config
	paths     config.Paths
	logger    *logging.Logger
	server    *server.Server
	listenErr error
}

func runTrayUI(tc trayConfig) {
	url := netaddr.DeviceURL(tc.config.Port)
	tooltip := "QuotaCliServer - " + url
	if tc.listenErr != nil {
		tooltip = fmt.Sprintf("QuotaCliServer - 端口 %d 无法监听，详见日志", tc.config.Port)
	}

	// The default Windows behaviour opens the menu on a left click too. The
	// product decided left click should do nothing and only the right click
	// should show the menu, so swallow the left click.
	systray.SetOnTapped(func() {})

	systray.Run(func() {
		systray.SetIcon(trayIcon)
		systray.SetTooltip(tooltip)

		copyItem := systray.AddMenuItem("复制设备地址", "复制 "+url)
		systray.AddSeparator()
		configItem := systray.AddMenuItem("打开配置文件夹", tc.paths.ConfigDir)
		logItem := systray.AddMenuItem("打开日志", tc.paths.LogFile)
		systray.AddSeparator()
		quitItem := systray.AddMenuItem("退出", "退出 QuotaCliServer")

		go handleMenuItem(copyItem.ClickedCh, func() {
			address := netaddr.DeviceURL(tc.config.Port)
			if err := setClipboardText(address); err != nil {
				tc.logger.Errorf("copy device address failed: %v", err)
				showErrorBox("复制失败", "无法写入剪贴板：\n"+err.Error())
				return
			}
			tc.logger.Infof("copied device address %s", address)
			if tc.listenErr == nil {
				systray.SetTooltip("QuotaCliServer - " + address)
			}
		})
		go handleMenuItem(configItem.ClickedCh, func() {
			if err := os.MkdirAll(tc.paths.ConfigDir, 0o700); err != nil {
				tc.logger.Errorf("open config folder failed: %v", err)
				showErrorBox("打开配置文件夹失败", "无法创建配置目录：\n"+tc.paths.ConfigDir+"\n\n"+err.Error())
				return
			}
			if err := openWithShell(tc.paths.ConfigDir); err != nil {
				tc.logger.Errorf("open config folder failed: %v", err)
				showErrorBox("打开配置文件夹失败", "无法打开：\n"+tc.paths.ConfigDir+"\n\n"+err.Error())
			}
		})
		go handleMenuItem(logItem.ClickedCh, func() {
			if err := startNotepad(tc.paths.LogFile); err != nil {
				tc.logger.Warnf("notepad failed (%v); trying the default file handler", err)
				if fallbackErr := openWithShell(tc.paths.LogFile); fallbackErr != nil {
					tc.logger.Errorf("open log failed: %v", fallbackErr)
					showErrorBox("打开日志失败", "无法打开：\n"+tc.paths.LogFile+"\n\n"+fallbackErr.Error())
				}
			}
		})
		go handleMenuItem(quitItem.ClickedCh, func() {
			systray.Quit()
		})

		if tc.listenErr == nil {
			tc.logger.Infof("tray ready url=%s", url)
		} else {
			tc.logger.Errorf("tray ready but HTTP listener is not running; see the error above")
		}
	}, func() {
		shutdownTray(tc)
	})
}

func handleMenuItem(events <-chan struct{}, action func()) {
	for range events {
		action()
	}
}

func shutdownTray(tc trayConfig) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tc.server.Shutdown(ctx); err != nil {
		tc.logger.Warnf("HTTP server shutdown: %v", err)
		_ = tc.server.Close()
	}
	tc.logger.Infof("quota-cli-server exiting from tray")
}
