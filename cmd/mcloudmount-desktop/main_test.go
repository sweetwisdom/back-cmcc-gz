package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/apptest"
	"mcloudmount/internal/apphost"
	"mcloudmount/internal/config"
)

func TestMain(m *testing.M) { os.Exit(apptest.Run(m)) }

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
