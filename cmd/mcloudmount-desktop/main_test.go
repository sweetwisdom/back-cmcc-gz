package main

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"mcloudmount/internal/apphost"
	"mcloudmount/internal/config"
)

func TestMain(m *testing.M) { os.Exit(apptest.Run(m)) }

func TestHiddenPageWaitsForTransfersAndResumes(t *testing.T) {
	apptest.Reset()
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true})
	defer w.Destroy()
	var busy atomic.Bool
	busy.Store(true)
	checked := make(chan struct{}, 1)
	manageIdlePage(w, 25*time.Millisecond, func() bool {
		active := busy.Load()
		select {
		case checked <- struct{}{}:
		default:
		}
		return active
	})
	w.Show()
	w.Hide()
	select {
	case <-checked:
	case <-time.After(3 * time.Second):
		t.Fatal("未触发挂起检查")
	}
	if w.Page().IsSuspended() {
		t.Fatal("传输中不应挂起页面")
	}
	busy.Store(false)
	for end := time.Now().Add(3 * time.Second); !w.Page().IsSuspended(); {
		if time.Now().After(end) {
			t.Fatal("传输结束后没有挂起")
		}
		time.Sleep(5 * time.Millisecond)
	}
	w.Show()
	if w.Page().IsSuspended() {
		t.Fatal("显示后未恢复")
	}
	// 迅速隐藏再恢复，上一轮等待不应触发传输检查。
	w.Hide()
	w.Show()
	select {
	case <-checked:
	default:
	}
	select {
	case <-checked:
		t.Fatal("页面恢复后仍触发挂起检查")
	case <-time.After(80 * time.Millisecond):
	}
}

func TestNativeFolderSelection(t *testing.T) {
	apptest.Reset()
	t.Setenv("MCLOUDMOUNT_HOME", t.TempDir())
	store, err := config.Open(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	d := &Desktop{host: &apphost.Host{Store: store}}
	if _, err := d.PickFolder(context.Background()); err == nil {
		t.Fatal("signed-out picker should be rejected")
	}
	_ = store.Update(func(c *config.Config) error { c.Account.Phone = "13800000000"; c.Account.Token = "test"; return nil })
	apptest.AnswerOpen([]string{`D:\中文资料`})
	got, err := d.PickFolder(context.Background())
	if err != nil || got != `D:\中文资料` {
		t.Fatal(got, err)
	}
	dialogs := apptest.Dialogs()
	if len(dialogs) != 1 || dialogs[0].Open == nil || !dialogs[0].Open.Directory {
		t.Fatalf("dialogs=%+v", dialogs)
	}
	apptest.AnswerOpen(nil)
	if got, err := d.PickFolder(context.Background()); got != "" || err != nil {
		t.Fatalf("cancel=%q %v", got, err)
	}
}
