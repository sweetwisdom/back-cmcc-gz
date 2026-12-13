//go:build windows

package davserver

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"mcloudmount/internal/platform"
)

// TestWindowsWebClientCopy is opt-in: it temporarily maps an unused drive to
// the in-memory cloud, exercising the real Windows redirector without an account.
func TestWindowsWebClientCopy(t *testing.T) {
	if os.Getenv("MCLOUDMOUNT_TEST_WEBCLIENT") != "1" {
		t.Skip("set MCLOUDMOUNT_TEST_WEBCLIENT=1 to exercise Windows WebClient")
	}
	e := newEnv(t)
	e.fs.EmptyFileDelay = time.Hour
	ds := New(e.fs, Options{Host: "127.0.0.1", User: e.user, Password: e.pass})
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		if r.Method == "PROPPATCH" || r.Method == "LOCK" {
			body, _ = io.ReadAll(io.LimitReader(r.Body, 16384))
			r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		rec := &webclientResponse{ResponseWriter: w}
		ds.Handler().ServeHTTP(rec, r)
		t.Logf("%s %s len=%d -> %d headers=%v request=%s response=%s", r.Method, r.URL.Path, r.ContentLength, rec.status, rec.Header(), body, rec.body.Bytes())
	}))
	t.Cleanup(hs.Close)
	u, _ := url.Parse(hs.URL)
	port, _ := strconv.Atoi(u.Port())
	drives := platform.FreeDrives()
	if len(drives) == 0 {
		t.Fatal("no unused drive letter")
	}
	drive := drives[0]
	ctx := context.Background()
	if err := platform.Mount(ctx, drive, "127.0.0.1", port, e.user, e.pass); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := platform.Unmount(ctx, drive); err != nil {
			t.Error(err)
		}
	})
	copyFile := windows.NewLazySystemDLL("kernel32.dll").NewProc("CopyFileExW")
	for _, size := range []int64{1 << 20, 122602937} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			name := fmt.Sprintf("setup-%d.exe", size)
			source := filepath.Join(t.TempDir(), name)
			f, err := os.Create(source)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.Truncate(size); err != nil {
				f.Close()
				t.Fatal(err)
			}
			f.WriteAt([]byte("MZ"), 0)
			f.Close()
			src, _ := windows.UTF16PtrFromString(source)
			dst, _ := windows.UTF16PtrFromString(drive + "\\" + name)
			ok, _, err := copyFile.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(dst)), 0, 0, 0, 1)
			if ok == 0 {
				t.Fatalf("CopyFileExW: %v", err)
			}
			if n := e.cloud.Find("/" + name); n == nil || int64(len(n.Data)) != size {
				t.Fatal("copied content missing or incomplete")
			}
		})
	}
}

type webclientResponse struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (w *webclientResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *webclientResponse) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.body.Len() < 16384 {
		limit := min(len(p), 16384-w.body.Len())
		w.body.Write(p[:limit])
	}
	return w.ResponseWriter.Write(p)
}
