// mCloudMount 桌面入口。业务接口与浏览器面板共用 apphost。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"mcloudmount/internal/apphost"
	"mcloudmount/internal/config"
	"mcloudmount/internal/icon"
	"mcloudmount/internal/platform"
	"mcloudmount/internal/service"
)

var version = "dev"

func displayVersion() string {
	if version == "dev" {
		return version
	}
	return "v" + version
}

// Desktop 是仅供受信任桌面窗口使用的原生能力。
type Desktop struct{ host *apphost.Host }

// PickFolder 选择本地备份目录，取消时返回空路径。
func (d *Desktop) PickFolder(ctx context.Context) (string, error) {
	if d.host == nil || !d.host.Store.Account().LoggedIn() {
		return "", errors.New("请先登录")
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: mygo.CallerWindow(ctx), Title: "选择要自动备份的本地文件夹", Directory: true})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

type DownloadResult struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

var downloadDone = mygo.NewEvent[DownloadResult]("downloadDone")

func main() { os.Exit(run()) }

func run() int {
	// CLI 生成绑定时，不读取用户数据、不启动备份，也不争用端口。
	desktop := &Desktop{}
	mygo.Bind(desktop)
	if os.Getenv("MYGO_GENERATE") != "" {
		if err := mygo.App.Run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	args := os.Args[1:]
	cli := len(args) > 0 && args[0] == "--cli"
	if cli {
		args = args[1:]
		platform.AttachParentConsole()
	}
	if len(args) > 0 && (!strings.HasPrefix(args[0], "-") || args[0] == "--version" || args[0] == "-v" || args[0] == "--help" || args[0] == "-h") {
		if !cli {
			platform.AttachParentConsole()
		}
		return runCommand(args[0], args[1:])
	}
	flags := flag.NewFlagSet("mcloudmount", flag.ContinueOnError)
	background := flags.Bool("background", false, "后台启动，不显示窗口")
	noWindow := flags.Bool("no-browser", false, "兼容旧参数：不显示窗口")
	verbose := flags.Bool("verbose", false, "输出运行日志")
	if flags.Parse(args) != nil {
		return 2
	}
	mygo.App.SetName("mCloudMount")
	mygo.App.SetVersion(version)
	mygo.App.SetMenu(nil)
	if !mygo.App.RequestSingleInstanceLock() {
		return 0
	}
	store, err := config.Open("")
	if err != nil {
		platform.Alert("mCloudMount", err.Error())
		return 1
	}
	var trayAvailable atomic.Bool
	host, err := apphost.Start(store, version, *verbose, trayAvailable.Load, func() { mygo.App.Quit() })
	if err != nil {
		platform.Alert("mCloudMount 启动失败", err.Error()+"\n请先退出旧版或控制台后台实例。")
		return 1
	}
	defer host.Close()
	desktop.host = host
	var win *mygo.Window
	var quitting bool
	show := func() {
		if quitting {
			return
		}
		if win == nil {
			win = newWorkspace(host, &quitting)
		}
		win.Show()
		// Windows 首次 Show 可能被启动进程的隐藏标志覆盖，按实际可见状态补显。
		if !win.IsVisible() {
			win.Show()
		}
		win.Restore()
		win.Focus()
	}
	openBrowser := func() {
		if host.Store.Get().WebAccess {
			go func() { _ = platform.OpenURL(host.Panel.URL()) }()
		}
	}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		viaCLI := false
		for _, a := range args {
			if a == "--cli" {
				viaCLI = true
			}
			if a == "--background" || a == "--no-browser" {
				return
			}
		}
		if viaCLI {
			openBrowser()
		} else {
			show()
		}
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		quitting = true
		if e.SessionEnding {
			host.Close()
		}
	})
	mygo.App.OnQuitCanceled(func() { quitting = false })
	stop := make(chan struct{})
	mygo.App.WhenReady(func() {
		if !*background && !*noWindow {
			if cli {
				openBrowser()
			} else {
				show()
			}
		}
		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "mcloudmount", Icon: icon.PNG(32, icon.Idle), ToolTip: "mCloudMount"})
		if err != nil {
			platform.Alert("托盘启动失败", err.Error())
			mygo.App.Quit()
			return
		}
		trayAvailable.Store(true)
		tray.OnClick(show)
		statusItem := &mygo.MenuItem{Label: "未挂载", Disabled: true}
		toggle := &mygo.MenuItem{Label: "挂载", Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			go func() {
				if host.Service.Running() {
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
					defer cancel()
					_ = host.Service.Stop(ctx)
				} else {
					_ = host.Service.Start(context.Background(), service.Options{})
				}
			}()
		}}
		openDrive := &mygo.MenuItem{Label: "打开盘符", Disabled: true, Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			go func() {
				if st := host.Service.Status(); st.Mounted {
					_ = platform.OpenPath(st.Drive + `\`)
				}
			}()
		}}
		menu := mygo.NewMenu([]*mygo.MenuItem{statusItem, mygo.Separator(), {Label: "打开工作台", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { show() }}, toggle, openDrive, {Label: "浏览器面板", Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			if host.Store.Get().WebAccess {
				go func() { _ = platform.OpenURL(host.Panel.URL()) }()
			} else {
				show()
			}
		}}, mygo.Separator(), {Label: "退出程序", Role: mygo.RoleQuit}})
		tray.OnRightClick(func() { tray.SetMenu(menu); tray.PopUpMenu(); tray.SetMenu(nil) })
		go func() {
			tick := time.NewTicker(time.Second)
			defer tick.Stop()
			var last trayState
			for {
				select {
				case <-stop:
					return
				case <-tick.C:
					next := readTrayState(host)
					if next == last {
						continue
					}
					if next.icon != last.icon {
						_ = tray.SetIcon(icon.PNG(32, next.icon), false)
					}
					if next.text != last.text {
						statusItem.SetLabel(next.text)
						tray.SetToolTip("mCloudMount：" + next.text)
					}
					toggle.SetEnabled(next.enabled)
					toggle.SetLabel(next.action)
					openDrive.SetEnabled(next.mounted)
					last = next
				}
			}
		}()
	})
	err = mygo.App.Run()
	close(stop)
	trayAvailable.Store(false)
	if err != nil {
		slog.Error("桌面程序退出异常", "error", err)
		platform.Alert("mCloudMount", err.Error())
		return 1
	}
	return 0
}

type trayState struct {
	icon             icon.State
	text, action     string
	enabled, mounted bool
}

func readTrayState(host *apphost.Host) trayState {
	st := host.Service.TrayStatus()
	state := trayState{text: "未挂载", action: "挂载", mounted: st.Mounted, enabled: host.Store.LoggedIn()}
	switch st.Phase {
	case service.PhaseRunning:
		state.icon, state.enabled = icon.Running, true
		if st.Mounted {
			state.text, state.action = "已挂载到 "+st.Drive, "卸载"
		} else {
			state.text, state.action = "WebDAV 运行中", "停止 WebDAV"
		}
	case service.PhaseStarting, service.PhaseStopping:
		state.icon, state.text, state.enabled = icon.Busy, st.Message, false
	case service.PhaseError:
		state.icon, state.text = icon.Error, "挂载出错"
	}
	return state
}

func newWorkspace(host *apphost.Host, quitting *bool) *mygo.Window {
	origin := strings.TrimSuffix(host.Panel.URL(), "/")
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: "mCloudMount · 云盘工作台", URL: host.Panel.DesktopURL(),
		Width: 1200, Height: 800, MinWidth: 960, MinHeight: 640, StateKey: "main",
		Hidden: true, Page: mygo.PageOptions{TrustedOrigins: []string{origin}},
	})
	_ = win.SetIcon(icon.PNG(256, icon.Idle))
	win.OnClose(func(e *mygo.CloseEvent) {
		if !*quitting {
			e.PreventDefault()
			win.Hide()
		}
	})
	page := win.Page()
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		u, err := url.Parse(e.URL)
		if err != nil {
			e.PreventDefault()
			return
		}
		if u.Scheme+"://"+u.Host != origin {
			e.PreventDefault()
			if u.Scheme == "https" || u.Scheme == "http" {
				go func() { _ = platform.OpenURL(e.URL) }()
			}
		}
	})
	downloads := 0
	page.OnWillDownload(func(e *mygo.DownloadEvent) {
		if e.Path != "" {
			downloads++
		}
	})
	page.OnDownloadDone(func(d *mygo.Download) {
		if downloads > 0 {
			downloads--
		}
		r := DownloadResult{Path: d.Path}
		if d.Err != nil {
			r.Error = d.Err.Error()
		}
		_ = downloadDone.Emit(win, r)
	})
	manageIdlePage(win, 30*time.Second, func() bool { return downloads > 0 || host.Panel.Transferring() })
	return win
}
