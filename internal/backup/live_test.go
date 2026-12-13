package backup

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mcloudmount/internal/cloud"
	"mcloudmount/internal/config"
	"mcloudmount/internal/vfs"
)

// 显式启用时仅使用临时配置副本和随机的新目录。
func TestLiveUpload(t *testing.T) {
	src := os.Getenv("MCLOUDMOUNT_TEST_CONFIG")
	if src == "" {
		t.Skip("未启用真实云盘测试")
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "config.json")
	if err = os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := config.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	c := cloud.New(store)
	remote := "/mCloudMount-test-" + config.RandomString(12)
	t.Log(remote)
	local := t.TempDir()
	f, err := os.Create(filepath.Join(local, "sample.bin"))
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	_, err = io.CopyN(io.MultiWriter(h, f), rand.Reader, 117<<20)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	m, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err = m.Apply("save", Task{Local: local, Remote: remote}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(2 * time.Second):
		}
		tasks, err := m.List()
		if err != nil || len(tasks) != 1 {
			t.Fatal(err)
		}
		a := tasks[0]
		if a.Error != "" || a.State == "等待重新登录" {
			t.Fatal(a.State, a.Error)
		}
		if a.Last > 0 && a.Pending == 0 && a.Active == 0 {
			break
		}
	}
	file, err := vfs.New(c).Resolve(ctx, remote+"/sample.bin")
	if err != nil {
		t.Fatal(err)
	}
	rd, err := c.OpenFile(ctx, file.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	got := sha256.New()
	if _, err = io.Copy(got, rd); err != nil {
		t.Fatal(err)
	}
	if string(got.Sum(nil)) != string(h.Sum(nil)) {
		t.Fatal("SHA256 不一致")
	}
	t.Log(fmt.Sprintf("SHA256 %x", got.Sum(nil)))
}
