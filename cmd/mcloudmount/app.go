package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"mcloudmount/internal/apphost"
	"mcloudmount/internal/config"
	"mcloudmount/internal/panel"
	"mcloudmount/internal/platform"
	"mcloudmount/internal/service"
	"mcloudmount/internal/tray"
)

func logFile() string { return filepath.Join(config.LegacyDir(), "logs", "mcloudmount.log") }
func fatal(format string, a ...any) int {
	msg := fmt.Sprintf(format, a...)
	slog.Error(msg)
	platform.Alert("mCloudMount", msg)
	return 1
}

// runApp 保留 CLI 的无窗口常驻模式，桌面入口位于 cmd/mcloudmount-desktop。
func runApp(args []string) int {
	fl := flag.NewFlagSet("mcloudmount", flag.ContinueOnError)
	background := fl.Bool("background", false, "后台启动")
	noBrowser := fl.Bool("no-browser", false, "不自动打开浏览器")
	verbose := fl.Bool("verbose", false, "同时在控制台输出日志")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	store, err := config.Open("")
	if err != nil {
		return fatal("读取配置失败: %v", err)
	}
	cfg := store.Get()
	port := cfg.PanelPort
	if port <= 0 {
		port = 8390
	}
	if panel.Probe(port) {
		if cfg.WebAccess && !*background && !*noBrowser {
			_ = platform.OpenURL(fmt.Sprintf("http://127.0.0.1:%d/", port))
		}
		return 0
	}
	var once sync.Once
	quitCh := make(chan struct{})
	quit := func() { once.Do(func() { close(quitCh) }) }
	host, err := apphost.Start(store, version, *verbose, tray.Running, quit)
	if err != nil {
		return fatal("启动失败: %v", err)
	}
	defer host.Close()
	if cfg.WebAccess && !*background && !*noBrowser {
		_ = platform.OpenURL(host.Panel.URL())
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		select {
		case <-sig:
			quit()
		case <-quitCh:
		}
	}()
	actions := tray.Actions{
		OpenPanel: func() {
			if store.Get().WebAccess {
				_ = platform.OpenURL(host.Panel.URL())
			} else {
				platform.Alert("mCloudMount", "浏览器访问已关闭，请使用桌面程序或修改配置中的 web_access。")
			}
		},
		Mount: func() { _ = host.Service.Start(context.Background(), service.Options{}) },
		Unmount: func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			_ = host.Service.Stop(ctx)
		},
		OpenDrive: func() {
			if st := host.Service.Status(); st.Mounted {
				_ = platform.OpenPath(st.Drive + `\`)
			}
		},
		Quit: quit, Status: host.Service.Status, LoggedIn: func() bool { return store.Account().LoggedIn() },
	}
	if tray.Supported() {
		go func() { <-quitCh; tray.Stop() }()
		tray.Run(actions)
		quit()
	} else {
		<-quitCh
	}
	return 0
}

var errNoInstance = errors.New("后台服务未运行")
