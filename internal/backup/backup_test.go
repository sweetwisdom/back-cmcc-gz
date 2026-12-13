package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mcloudmount/internal/cloud"
	"mcloudmount/internal/cloud/cloudtest"
	"mcloudmount/internal/config"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func waitFor(t *testing.T, m *Manager, ok func() bool) {
	t.Helper()
	until := time.Now().Add(24 * time.Second)
	for !ok() {
		if time.Now().After(until) {
			tasks, err := m.List()
			t.Fatalf("等待超时 %+v %v", tasks, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
func fixture(t *testing.T) (*cloudtest.Server, *cloud.Client) {
	s := cloudtest.New()
	t.Cleanup(s.Close)
	store, err := config.Open(filepath.Join(t.TempDir(), "config.json"))
	check(t, err)
	check(t, store.Update(func(c *config.Config) error {
		c.Account = config.Account{Phone: "13800000000", UserID: "u", Token: s.Token}
		return nil
	}))
	c := cloud.New(store)
	c.SetPersonalURL(s.PersonalURL())
	return s, c
}
func TestWatchAndIsolation(t *testing.T) {
	t.Parallel()
	s, c := fixture(t)
	m, err := Open(c)
	check(t, err)
	defer m.Close()
	m.Start()
	local := t.TempDir()
	file := filepath.Join(local, "file.txt")
	check(t, os.WriteFile(file, []byte("one"), 0600))
	for _, n := range []string{"~$file.doc", "note.tmp", "file.part", "file.crdownload", "file.log"} {
		check(t, os.WriteFile(filepath.Join(local, n), []byte("skip"), 0600))
	}
	check(t, m.Apply("save", Task{Local: local, Remote: "/A", Exclude: "*.log"}))
	check(t, m.Apply("save", Task{Local: t.TempDir(), Remote: "/B"}))
	has := func(p, data string) bool { n := s.Find(p); return n != nil && string(n.Data) == data }
	waitFor(t, m, func() bool { return has("/A/file.txt", "one") && s.Find("/B") != nil })
	if len(s.Children(s.Find("/A").ID)) != 1 {
		t.Fatal("过滤失败")
	}
	tasks, err := m.List()
	check(t, err)
	a := tasks[0]
	check(t, m.Apply("scan", a))
	check(t, os.MkdirAll(filepath.Join(local, "sub", "empty"), 0700))
	check(t, os.WriteFile(filepath.Join(local, "sub", "new"), []byte("new"), 0600))
	check(t, os.WriteFile(file, []byte("two"), 0600))
	waitFor(t, m, func() bool {
		return has("/A/file.txt", "two") && s.Find("/A/sub/empty") != nil && has("/A/sub/new", "new")
	})
	check(t, os.Rename(file, filepath.Join(local, "renamed")))
	waitFor(t, m, func() bool { return has("/A/renamed", "two") })
	check(t, os.Remove(filepath.Join(local, "renamed")))
	check(t, m.Apply("pause", a))
	check(t, m.Apply("resume", a))
	check(t, c.Store().Update(func(cfg *config.Config) error { cfg.Account.UserID = "other"; return nil }))
	tasks, err = m.List()
	check(t, err)
	if len(tasks) != 0 || m.Apply("delete", a) == nil {
		t.Fatal("账号隔离失败")
	}
	check(t, c.Store().Update(func(cfg *config.Config) error { cfg.Account.UserID = "u"; return nil }))
	check(t, m.Apply("delete", a))
	if !has("/A/file.txt", "two") || !has("/A/renamed", "two") {
		t.Fatal("误删云端文件")
	}
}
func TestRetryAndRestart(t *testing.T) {
	t.Parallel()
	s, c := fixture(t)
	m, err := Open(c)
	check(t, err)
	defer func() { m.Close() }()
	root := t.TempDir()
	check(t, os.WriteFile(filepath.Join(root, "one"), []byte("one"), 0600))
	s.SetFailParts(100)
	check(t, m.Apply("save", Task{Local: root, Remote: "/retry"}))
	waitFor(t, m, func() bool { a, err := m.List(); check(t, err); return a[0].Failed > 0 })
	s.SetFailParts(0)
	waitFor(t, m, func() bool {
		a, err := m.List()
		check(t, err)
		return a[0].Pending == 0 && s.Find("/retry/one") != nil
	})
	calls := s.CallCount("hcy/file/create")
	check(t, m.Close())
	check(t, os.WriteFile(filepath.Join(root, "two"), []byte("two"), 0600))
	m, err = Open(c)
	check(t, err)
	m.Start()
	waitFor(t, m, func() bool { return s.Find("/retry/two") != nil })
	if s.CallCount("hcy/file/create") != calls+1 {
		t.Fatal("重复上传未修改文件")
	}
}

func TestChangeDuringUpload(t *testing.T) {
	t.Parallel()
	s, c := fixture(t)
	m, err := Open(c)
	check(t, err)
	defer m.Close()
	gate := make(chan struct{})
	s.SetPartGate(gate)
	defer func() {
		if gate != nil {
			close(gate)
		}
	}()
	root := t.TempDir()
	file := filepath.Join(root, "file")
	check(t, os.WriteFile(file, []byte("old"), 0600))
	check(t, m.Apply("save", Task{Local: root, Remote: "/changes"}))
	waitFor(t, m, func() bool { return s.CallCount("part") > 0 })
	check(t, os.WriteFile(file, []byte("latest"), 0600))
	close(gate)
	gate = nil
	waitFor(t, m, func() bool { n := s.Find("/changes/file"); return n != nil && string(n.Data) == "latest" })
	check(t, c.Store().Update(func(cfg *config.Config) error { cfg.Account.TokenExpireMs = 1; return nil }))
	tasks, err := m.List()
	check(t, err)
	if tasks[0].State != "等待重新登录" {
		t.Fatal(tasks)
	}
	check(t, c.Store().Update(func(cfg *config.Config) error { cfg.Account.TokenExpireMs = 0; return nil }))
	tasks, err = m.List()
	check(t, err)
	if tasks[0].State == "等待重新登录" {
		t.Fatal(tasks)
	}
}
