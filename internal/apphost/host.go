// Package apphost 管理桌面程序与控制台共用的后台服务生命周期。
package apphost

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mcloudmount/internal/backup"
	"mcloudmount/internal/cloud"
	"mcloudmount/internal/config"
	"mcloudmount/internal/logx"
	"mcloudmount/internal/panel"
	"mcloudmount/internal/platform"
	"mcloudmount/internal/service"
)

type Host struct {
	Store   *config.Store
	Service *service.Service
	Backups *backup.Manager
	Panel   *panel.Panel
	stop    chan struct{}
	once    sync.Once
}

func Start(store *config.Store, version string, verbose bool, trayAvailable func() bool, quit func()) (*Host, error) {
	cfg := store.Get()
	ring := logx.Setup(logx.Options{Level: cfg.LogLevel, File: filepath.Join(config.LegacyDir(), "logs", "mcloudmount.log"), Console: verbose})
	client := cloud.New(store)
	h := &Host{Store: store, Service: service.New(store, client), stop: make(chan struct{})}
	token := config.RandomString(48)
	h.Panel = panel.New(panel.Options{Store: store, Service: h.Service, Logs: ring, Version: version, TrayAvailable: trayAvailable, Quit: quit, AccessToken: token})
	port := cfg.PanelPort
	if port <= 0 {
		port = 8390
	}
	// 先取得端口，再打开数据库和启动任务，避免第二个实例触碰运行中的备份。
	if err := h.Panel.Listen(port); err != nil {
		logx.Close()
		return nil, fmt.Errorf("控制面板端口 %d 无法启动: %w", port, err)
	}
	if err := config.WritePrivateFile(filepath.Join(filepath.Dir(store.Path()), "panel-session"), []byte(token)); err != nil {
		h.Panel.Shutdown(context.Background())
		logx.Close()
		return nil, err
	}
	var err error
	h.Backups, err = backup.Open(client)
	if err != nil {
		h.Panel.Shutdown(context.Background())
		_ = os.Remove(filepath.Join(filepath.Dir(store.Path()), "panel-session"))
		logx.Close()
		return nil, err
	}
	h.Panel.SetBackups(h.Backups)
	h.Backups.Start()
	go func() {
		if err := h.Panel.Serve(); err != nil {
			slog.Error("控制面板异常退出", "error", err)
			quit()
		}
	}()
	slog.Info("mCloudMount 启动", "version", version, "config", store.Path(), "url", h.Panel.URL())
	platform.RefreshAutostart()
	acct := store.Account()
	if cfg.AutoMount && acct.LoggedIn() && !acct.Expired(time.Now()) {
		go func() {
			for i := 0; i < 4; i++ {
				select {
				case <-h.stop:
					return
				default:
				}
				err := h.Service.Start(context.Background(), service.Options{})
				if err == nil || h.Service.Status().Phase == service.PhaseIdle {
					return
				}
				select {
				case <-h.stop:
					return
				case <-time.After(time.Duration(10*(i+1)) * time.Second):
				}
			}
		}()
	}
	return h, nil
}

func (h *Host) Close() {
	h.once.Do(func() {
		close(h.stop)
		slog.Info("正在退出…")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		h.Panel.Shutdown(ctx)
		cancel()
		_ = h.Backups.Close()
		h.Service.Shutdown()
		_ = os.Remove(filepath.Join(filepath.Dir(h.Store.Path()), "panel-session"))
		slog.Info("已退出")
		logx.Close()
	})
}
