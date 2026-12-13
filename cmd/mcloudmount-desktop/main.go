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
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "setup-webclient":
			if err := platform.SetupWebClient(); err != nil {
				platform.Alert("WebClient 优化失败", err.Error())
				return 1
			}
			return 0
		case "version":
			fmt.Println("mCloudMount", version)
			return 0
		}
	}
	flags := flag.NewFlagSet("mcloudmount", flag.ContinueOnError)
	background := flags.Bool("background", false, "后台启动，不显示窗口")
	noWindow := flags.Bool("no-browser", false, "兼容旧参数：不显示窗口")
	verbose := flags.Bool("verbose", false, "输出运行日志")
	if flags.Parse(os.Args[1:]) != nil {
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
		if win != nil {
			win.Show()
			// Windows 首次 Show 可能被启动进程的隐藏标志覆盖，按实际可见状态补显。
			if !win.IsVisible() {
				win.Show()
			}
			win.Restore()
			win.Focus()
		}
	}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		for _, a := range args {
			if a == "--background" || a == "--no-browser" {
				return
			}
		}
		show()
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
		origin := strings.TrimSuffix(host.Panel.URL(), "/")
		win = mygo.NewWindow(mygo.WindowOptions{Title: "mCloudMount · 云盘工作台", URL: host.Panel.DesktopURL(), Width: 1200, Height: 800, MinWidth: 960, MinHeight: 640, StateKey: "main", Hidden: *background || *noWindow, Page: mygo.PageOptions{TrustedOrigins: []string{origin}}})
		_ = win.SetIcon(icon.PNG(256, icon.Idle))
		win.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				e.PreventDefault()
				win.Hide()
			}
		})
		win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
			u, err := url.Parse(e.URL)
			if err != nil {
				return
			}
			if u.Scheme+"://"+u.Host != origin {
				e.PreventDefault()
				if u.Scheme == "https" || u.Scheme == "http" {
					go func() { _ = platform.OpenURL(e.URL) }()
				}
			}
		})
		win.Page().OnDownloadDone(func(d *mygo.Download) {
			r := DownloadResult{Path: d.Path}
			if d.Err != nil {
				r.Error = d.Err.Error()
			}
			_ = downloadDone.Emit(win, r)
		})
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
		menu := mygo.NewMenu([]*mygo.MenuItem{statusItem, mygo.Separator(), {Label: "打开工作台", Click: func(_ *mygo.MenuItem, _ *mygo.Window) { show() }}, toggle, {Label: "打开盘符", Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			go func() {
				if st := host.Service.Status(); st.Mounted {
					_ = platform.OpenPath(st.Drive + `\`)
				}
			}()
		}}, {Label: "浏览器面板", Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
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
			for {
				select {
				case <-stop:
					return
				case <-tick.C:
					st := host.Service.Status()
					state, text := icon.Idle, "未挂载"
					switch st.Phase {
					case service.PhaseRunning:
						state, text = icon.Running, "已挂载 "+st.Drive
					case service.PhaseStarting, service.PhaseStopping:
						state, text = icon.Busy, st.Message
					case service.PhaseError:
						state, text = icon.Error, "挂载出错"
					}
					statusItem.SetLabel(text)
					toggle.SetEnabled(st.Phase != service.PhaseStarting && st.Phase != service.PhaseStopping && (host.Store.Account().LoggedIn() || host.Service.Running()))
					if host.Service.Running() {
						toggle.SetLabel("卸载")
					} else {
						toggle.SetLabel("挂载")
					}
					tray.SetToolTip("mCloudMount：" + text)
					_ = tray.SetIcon(icon.PNG(32, state), false)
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
