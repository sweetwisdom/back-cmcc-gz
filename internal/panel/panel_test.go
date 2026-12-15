package panel_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"mcloudmount/internal/backup"
	"mcloudmount/internal/cloud"
	"mcloudmount/internal/cloud/cloudtest"
	"mcloudmount/internal/config"
	"mcloudmount/internal/logx"
	"mcloudmount/internal/panel"
	"mcloudmount/internal/service"
)

type env struct {
	t     *testing.T
	fake  *cloudtest.Server
	store *config.Store
	h     http.Handler
	quit  chan struct{}
}

func setup(t *testing.T, loggedIn bool) *env {
	t.Setenv("MCLOUDMOUNT_HOME", t.TempDir())
	fake := cloudtest.New()
	t.Cleanup(fake.Close)
	store, err := config.Open(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if loggedIn {
		_ = store.Update(func(c *config.Config) error {
			c.Account.Phone, c.Account.Token, c.Account.UserID = "13800000000", fake.Token, "u1"
			return nil
		})
	}
	cl := cloud.New(store)
	cl.SetPersonalURL(fake.PersonalURL())
	cl.UserDomainURL = fake.UserURL()
	cl.RetryBase = time.Millisecond
	e := &env{t: t, fake: fake, store: store, quit: make(chan struct{}, 1)}
	m, err := backup.Open(cl)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	svc := service.New(store, cl)
	t.Cleanup(svc.Shutdown)
	p := panel.New(panel.Options{Backups: m,
		Store: store, Service: svc, Logs: logx.NewRing(50), Version: "test",
		Quit: func() { e.quit <- struct{}{} },
	})
	e.h = p.Handler()
	return e
}

func (e *env) do(method, target string, body any, hdr map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "http://127.0.0.1:8390"+target, rd)
	if method == http.MethodPost {
		req.Header.Set("X-MCM", "1")
	}
	for k, v := range hdr {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

func TestSecurity(t *testing.T) {
	e := setup(t, true)
	req := httptest.NewRequest("GET", "http://evil.example:8390/api/status", nil)
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("foreign host = %d", w.Code)
	}
	if w, _ := e.do("POST", "/api/logout", map[string]any{}, map[string]string{"X-MCM": ""}); w.Code != http.StatusForbidden {
		t.Fatalf("missing header = %d", w.Code)
	}
	if w, _ := e.do("POST", "/api/logout", map[string]any{}, map[string]string{"Origin": "http://evil.example"}); w.Code != http.StatusForbidden {
		t.Fatalf("foreign origin = %d", w.Code)
	}
	if w, _ := e.do("GET", "/api/files/download?id=x", nil, map[string]string{"Sec-Fetch-Site": "cross-site"}); w.Code != http.StatusForbidden {
		t.Fatalf("cross-site download = %d", w.Code)
	}
	w, _ = e.do("GET", "/", nil, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "mCloudMount") || w.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("index = %d", w.Code)
	}
	if e.store.Account().Token == "" {
		t.Fatal("logout should not have run")
	}
}

func TestStatusAndLogin(t *testing.T) {
	e := setup(t, false)
	_, st := e.do("GET", "/api/status", nil, nil)
	if st["logged_in"] != false || st["phase"] != "idle" {
		t.Fatalf("status = %v", st)
	}
	if w, _ := e.do("POST", "/api/mount", map[string]any{}, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("mount without login = %d", w.Code)
	}
	if w, _ := e.do("POST", "/api/login/send", map[string]any{"phone": "123"}, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("bad phone = %d", w.Code)
	}
	if w, b := e.do("POST", "/api/login/send", map[string]any{"phone": "13800000000"}, nil); w.Code != 200 {
		t.Fatalf("send = %d %v", w.Code, b)
	}
	if w, _ := e.do("POST", "/api/login/send", map[string]any{"phone": "13800000000"}, nil); w.Code != http.StatusTooManyRequests {
		t.Fatalf("resend = %d", w.Code)
	}
	_, st = e.do("GET", "/api/status", nil, nil)
	if st["pending_phone"] != "13800000000" {
		t.Fatalf("pending = %v", st["pending_phone"])
	}
	if w, _ := e.do("POST", "/api/login/verify", map[string]any{"phone": "13800000000", "code": "000000"}, nil); w.Code == 200 {
		t.Fatal("wrong code accepted")
	}
	if w, b := e.do("POST", "/api/login/verify", map[string]any{"phone": "13800000000", "code": e.fake.SMSCode}, nil); w.Code != 200 {
		t.Fatalf("verify = %d %v", w.Code, b)
	}
	_, st = e.do("GET", "/api/status", nil, nil)
	if st["logged_in"] != true || st["account"] != "138****0000" {
		t.Fatalf("status after login = %v", st)
	}
	if w, _ := e.do("POST", "/api/logout", map[string]any{}, nil); w.Code != 200 {
		t.Fatalf("logout = %d", w.Code)
	}
	if e.store.Account().LoggedIn() {
		t.Fatal("still logged in")
	}
}

func TestFiles(t *testing.T) {
	e := setup(t, true)
	e.fake.AddFile("/", "b.txt", []byte("hello"))
	e.fake.AddDir("/", "A")
	e.fake.AddFile("/", "__mcm_tmp_x", []byte("x"))

	w, b := e.do("GET", "/api/files?folder=/", nil, nil)
	if w.Code != 200 {
		t.Fatalf("list = %d %v", w.Code, b)
	}
	items := b["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["name"] != "A" {
		t.Fatalf("items = %v", items)
	}
	fileID := items[1].(map[string]any)["id"].(string)

	if w, _ := e.do("POST", "/api/files/mkdir", map[string]any{"parent": "/", "name": "bad/name"}, nil); w.Code != 400 {
		t.Fatalf("bad name = %d", w.Code)
	}
	if w, b := e.do("POST", "/api/files/mkdir", map[string]any{"parent": "/", "name": "新建"}, nil); w.Code != 200 {
		t.Fatalf("mkdir = %d %v", w.Code, b)
	}
	if w, b := e.do("POST", "/api/files/rename", map[string]any{"id": fileID, "name": "c.txt", "parent": "/"}, nil); w.Code != 200 {
		t.Fatalf("rename = %d %v", w.Code, b)
	}
	w, _ = e.do("GET", "/api/files/download?id="+fileID+"&name=c.txt&size=5", nil, nil)
	if w.Code != 200 || w.Body.String() != "hello" || !strings.Contains(w.Header().Get("Content-Disposition"), "c.txt") {
		t.Fatalf("download = %d %q %q", w.Code, w.Body.String(), w.Header().Get("Content-Disposition"))
	}
	data := bytes.Repeat([]byte("0123456789"), 1000)
	w, b = e.do("POST", "/api/files/upload?parent=/&name="+"上传.bin", data, nil)
	if w.Code != 200 {
		t.Fatalf("upload = %d %v", w.Code, b)
	}
	if got := e.fake.Find("/上传.bin"); got == nil || !bytes.Equal(got.Data, data) {
		t.Fatal("uploaded content mismatch")
	}
	if w, b := e.do("POST", "/api/files/delete", map[string]any{"ids": []string{fileID}, "parent": "/"}, nil); w.Code != 200 {
		t.Fatalf("delete = %d %v", w.Code, b)
	}
	_, b = e.do("GET", "/api/files?folder=/", nil, nil)
	for _, it := range b["items"].([]any) {
		if it.(map[string]any)["id"] == fileID {
			t.Fatal("deleted file still listed")
		}
	}
}

func TestSettingsAndQuit(t *testing.T) {
	e := setup(t, true)
	if w, b := e.do("POST", "/api/settings", map[string]any{"auto_mount": true, "drive": "y", "port": 18000}, nil); w.Code != 200 {
		t.Fatalf("settings = %d %v", w.Code, b)
	}
	cfg := e.store.Get()
	if !cfg.AutoMount || cfg.Mount.Drive != "Y:" || cfg.Mount.Port != 18000 {
		t.Fatalf("cfg = %+v", cfg.Mount)
	}
	if w, _ := e.do("POST", "/api/settings", map[string]any{"port": 80}, nil); w.Code != 400 {
		t.Fatalf("bad port = %d", w.Code)
	}
	_, b := e.do("GET", "/api/settings", nil, nil)
	if b["auto_mount"] != true || b["drive"] != "Y:" {
		t.Fatalf("get settings = %v", b)
	}
	if w, _ := e.do("GET", "/api/logs", nil, nil); w.Code != 200 {
		t.Fatal("logs")
	}
	e.do("POST", "/api/quit", map[string]any{}, nil)
	select {
	case <-e.quit:
	case <-time.After(2 * time.Second):
		t.Fatal("quit not called")
	}
}

func TestStandaloneDAV(t *testing.T) {
	e := setup(t, true)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/"
	save := func(body map[string]any, want int) {
		t.Helper()
		w, _ := e.do("POST", "/api/settings", body, nil)
		if w.Code != want {
			t.Fatalf("save status %d, want %d", w.Code, want)
		}
	}
	save(map[string]any{"port": port, "webdav_user": " test-user ", "webdav_password": "abc:123 "}, 200)
	for _, bad := range []map[string]any{
		{"webdav_user": "bad:name"}, {"webdav_user": " "}, {"webdav_password": " "},
		{"webdav_password": "mcloud"}, {"webdav_password": "a\nb"},
	} {
		save(bad, 400)
	}
	reopened, err := config.Open(e.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	cfg := reopened.Get().Mount
	if cfg.DavUser != "test-user" || cfg.DavPassword != "abc:123 " {
		t.Fatal("credentials not preserved")
	}
	_, settings := e.do("GET", "/api/settings", nil, nil)
	if settings["webdav_url"] != url {
		t.Fatal("unexpected DAV address")
	}
	wait := func(phase string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			_, st := e.do("GET", "/api/status", nil, nil)
			if st["phase"] == "error" {
				t.Fatal(st["error"])
			}
			if st["phase"] == phase && st["server_running"] == (phase == "running") && st["mounted"] == false {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("did not reach %s without a drive", phase)
	}
	start := func() {
		t.Helper()
		if w, _ := e.do("POST", "/api/mount?webdav_only=1", map[string]any{}, nil); w.Code != 202 {
			t.Fatal(w.Code)
		}
		wait("running")
	}
	probe := func(user, password string, want int) {
		t.Helper()
		req, err := http.NewRequest("PROPFIND", url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Depth", "0")
		req.SetBasicAuth(user, password)
		resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("PROPFIND status %d, want %d", resp.StatusCode, want)
		}
	}
	start()
	probe("test-user", "abc:123 ", 207)
	probe("test-user", "wrong", 401)
	save(map[string]any{"webdav_password": "new-password"}, 409)
	save(map[string]any{"web_access": true}, 200)
	e.do("POST", "/api/unmount", map[string]any{}, nil)
	wait("idle")
	save(map[string]any{"webdav_password": "new-password"}, 200)
	start()
	probe("test-user", "abc:123 ", 401)
	probe("test-user", "new-password", 207)
}

func TestBackupAPI(t *testing.T) {
	e := setup(t, true)
	body := map[string]any{"Name": "资料备份", "Enabled": false, "Local": t.TempDir(), "Remote": "/test"}
	if w, _ := e.do("POST", "/api/backups/save", body, map[string]string{"X-MCM": ""}); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w, _ := e.do("POST", "/api/backups/save", body, nil); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w, _ := e.do("GET", "/api/backups", nil, nil)
	var tasks []backup.Task
	if err := json.Unmarshal(w.Body.Bytes(), &tasks); err != nil || len(tasks) != 1 {
		t.Fatal(w.Body.String())
	}
	if tasks[0].Name != "资料备份" || !tasks[0].Paused || tasks[0].Enabled == nil || *tasks[0].Enabled {
		t.Fatal(tasks[0])
	}
	for _, op := range []string{"pause", "resume", "scan", "retry", "delete"} {
		if w, _ := e.do("POST", "/api/backups/"+op, tasks[0], nil); w.Code != 200 {
			t.Fatal(op, w.Body.String())
		}
	}
}

func TestDesktopSessionAndBrowserAccess(t *testing.T) {
	e := setup(t, true)
	p := panel.New(panel.Options{Store: e.store, Service: service.New(e.store, cloud.New(e.store)), AccessToken: "desktop-test-secret"})
	e.h = p.Handler()
	for _, path := range []string{"/", "/api/status", "/api/settings", "/assets/unknown.js"} {
		if w, _ := e.do("GET", path, nil, nil); w.Code != 403 {
			t.Fatalf("browser %s = %d", path, w.Code)
		}
	}
	if w, _ := e.do("GET", "/desktop/wrong", nil, nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
	w, _ := e.do("GET", "/desktop/desktop-test-secret", nil, nil)
	if w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatal(w.Code, w.Header())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal(cookies)
	}
	if w, _ := e.do("GET", "/api/status", nil, map[string]string{"Cookie": cookies[0].String()}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w, _ := e.do("GET", "/api/settings", nil, map[string]string{"X-MCM-Token": "desktop-test-secret"}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w, _ := e.do("GET", "/api/status", nil, map[string]string{"X-MCM-Token": "bad"}); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w, _ := e.do("POST", "/api/settings", map[string]any{"web_access": true}, map[string]string{"X-MCM-Token": "desktop-test-secret"}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w, _ := e.do("GET", "/", nil, nil); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if !e.store.Get().WebAccess {
		t.Fatal("web access not persisted")
	}
	if w, _ := e.do("POST", "/api/settings", map[string]any{"web_access": false}, nil); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w, _ := e.do("GET", "/api/settings", nil, nil); w.Code != 403 {
		t.Fatal("browser access remained enabled")
	}
	if w, _ := e.do("GET", "/api/status", nil, map[string]string{"Cookie": cookies[0].String()}); w.Code != 200 {
		t.Fatal("desktop lost access")
	}
}

func TestReactStaticAssets(t *testing.T) {
	e := setup(t, false)
	w, _ := e.do("GET", "/", nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	body := w.Body.String()
	start := strings.Index(body, "/assets/")
	if start < 0 {
		t.Fatal("missing React entry")
	}
	asset := strings.SplitN(body[start:], "\"", 2)[0]
	w, _ = e.do("GET", asset, nil, nil)
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("asset %s: %d %v", asset, w.Code, w.Header())
	}
	if w, _ = e.do("GET", "/assets/does-not-exist.js", nil, nil); w.Code != 404 {
		t.Fatal("missing asset must not serve HTML")
	}
	if w, _ = e.do("GET", "/api/unknown", nil, nil); w.Code != 404 {
		t.Fatal("unknown API must not serve HTML")
	}
}
