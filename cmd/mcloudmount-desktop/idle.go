package main

import (
	"log/slog"
	"time"

	"github.com/egoist/mygo"
)

// 所有状态都由 MyGo 主线程维护。计时器只投递通知，恢复窗口后丢弃已排队的旧通知。
func manageIdlePage(win *mygo.Window, delay time.Duration, transferring func() bool) {
	page := win.Page()
	var timer *time.Timer
	var generation uint64
	cancel := func() {
		generation++
		if timer != nil {
			timer.Stop()
			timer = nil
		}
	}
	visible := func() bool { return win.IsVisible() && !win.IsMinimized() }
	wake := func() {
		if !visible() {
			return
		}
		cancel()
		page.Resume()
		page.SetMemoryTarget(mygo.MemoryNormal)
		slog.Debug("工作台已恢复")
	}
	var schedule func()
	schedule = func() {
		cancel()
		id := generation
		timer = time.AfterFunc(delay, func() {
			mygo.App.WhenReady(func() {
				if id != generation || win.IsDestroyed() || visible() {
					return
				}
				if transferring() {
					schedule()
					return
				}
				page.Suspend(func(err error) {
					if win.IsDestroyed() {
						return
					}
					if id != generation || visible() {
						// 挂起是异步的，旧请求有可能在窗口恢复之后才完成。
						if visible() {
							page.Resume()
						}
						return
					}
					if err != nil {
						slog.Debug("工作台未挂起，继续使用低内存模式", "error", err)
						return
					}
					slog.Debug("工作台已挂起")
				})
			})
		})
	}
	idle := func() {
		page.SetMemoryTarget(mygo.MemoryLow)
		schedule()
	}
	win.OnHide(idle)
	win.OnMinimize(idle)
	win.OnShow(wake)
	win.OnRestore(wake)
	win.OnClosed(cancel)
}
