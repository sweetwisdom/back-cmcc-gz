// Package backup 管理与挂载服务相互独立的单向目录备份。
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"mcloudmount/internal/cloud"
	"mcloudmount/internal/config"
	"mcloudmount/internal/transfer"
	"mcloudmount/internal/vfs"
	_ "modernc.org/sqlite"
)

type Task struct {
	ID                     int64
	Name                   string
	Enabled                *bool `json:",omitempty"`
	Local, Remote, Exclude string
	Paused                 bool
	Pending, Failed        int
	Error, State           string
	Last                   int64
	Done, Total            int64
	Active                 int
}
type Manager struct {
	mu           sync.Mutex
	db           *sql.DB
	client       *cloud.Client
	owner, token string
	expires      int64
	runs         map[int64]*runner
	slots        chan struct{}
	stop         chan struct{}
	blocked      bool
	dirMu        sync.Mutex
}

func Open(c *cloud.Client) (*Manager, error) {
	db, err := sql.Open("sqlite", filepath.Join(filepath.Dir(c.Store().Path()), "backup.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
PRAGMA foreign_keys=ON;
PRAGMA busy_timeout=5000;
PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS tasks(id INTEGER PRIMARY KEY AUTOINCREMENT,owner TEXT,local TEXT,remote TEXT COLLATE NOCASE,exclude TEXT,paused INTEGER DEFAULT 0,last INTEGER DEFAULT 0,name TEXT NOT NULL DEFAULT '',UNIQUE(owner,remote));
CREATE TABLE IF NOT EXISTS files(task INTEGER REFERENCES tasks ON DELETE CASCADE,rel TEXT,size INTEGER,mtime INTEGER,hash TEXT DEFAULT '',due INTEGER,attempt INTEGER DEFAULT 0,error TEXT DEFAULT '',PRIMARY KEY(task,rel));
CREATE INDEX IF NOT EXISTS pending ON files(task,due) WHERE due>0;`)
	if err != nil {
		db.Close()
		return nil, err
	}
	if err = migrateTaskNames(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("升级备份任务名称失败: %w", err)
	}
	m := &Manager{db: db, client: c, runs: map[int64]*runner{}, slots: make(chan struct{}, 3), stop: make(chan struct{})}
	return m, nil
}

func (m *Manager) Start() {
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			m.mu.Lock()
			if err := m.syncAccount(); err != nil {
				slog.Error("备份初始化失败", "error", err)
			}
			m.mu.Unlock()
			select {
			case <-tick.C:
			case <-m.stop:
				return
			}
		}
	}()
}
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	close(m.stop)
	m.stopAll()
	return m.db.Close()
}
func (m *Manager) stopAll() {
	for _, r := range m.runs {
		r.cancel()
	}
	for id, r := range m.runs {
		<-r.done
		delete(m.runs, id)
	}
}
func identity(a config.Account) string {
	if !a.LoggedIn() {
		return ""
	}
	if a.UserID != "" {
		return a.UserID
	}
	return "phone:" + a.Phone
}

func (m *Manager) syncAccount() error {
	select {
	case <-m.stop:
		return nil
	default:
	}
	a := m.client.Store().Account()
	owner := identity(a)
	blocked := a.Expired(time.Now())
	if owner == m.owner && a.Token == m.token && a.TokenExpireMs == m.expires {
		for _, r := range m.runs {
			blocked = blocked || r.auth.Load()
		}
		if blocked && !m.blocked {
			m.stopAll()
			m.blocked = true
		}
		return nil
	}
	m.stopAll()
	m.owner, m.token, m.blocked = owner, a.Token, blocked
	m.expires = a.TokenExpireMs
	if owner == "" || blocked {
		return nil
	}
	tasks, err := m.list()
	if err != nil {
		m.owner = ""
		return err
	}
	for _, t := range tasks {
		m.start(t)
	}
	return nil
}
func (m *Manager) start(t Task) {
	if t.Paused || m.blocked {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := cloud.New(m.client.Store().Snapshot())
	c.SetPersonalURL(m.client.PersonalURL())
	if a := c.Store().Account(); a.Token != m.token || identity(a) != m.owner {
		cancel()
		return
	}
	r := &runner{Task: t, m: m, ctx: ctx, cancel: cancel, done: make(chan struct{}), scan: make(chan struct{}, 1), client: c, writer: transfer.Writer{Cloud: c, Index: vfs.New(c), Wait: 10 * time.Second}}
	m.runs[t.ID] = r
	go r.run()
}
func (m *Manager) List() ([]Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.syncAccount(); err != nil {
		return nil, err
	}
	return m.list()
}
func (m *Manager) list() ([]Task, error) {
	rows, err := m.db.Query(`SELECT id,local,remote,exclude,paused,last,name,
(SELECT count(*) FROM files WHERE task=id AND due>0),
(SELECT count(*) FROM files WHERE task=id AND due>0 AND error!=''),
coalesce((SELECT rel||' · '||error FROM files WHERE task=id AND due>0 AND error!='' LIMIT 1),'')
FROM tasks WHERE owner=? ORDER BY id`, m.owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		if err = rows.Scan(&t.ID, &t.Local, &t.Remote, &t.Exclude, &t.Paused, &t.Last, &t.Name, &t.Pending, &t.Failed, &t.Error); err != nil {
			return nil, err
		}
		if t.Name == "" {
			t.Name = filepath.Base(t.Local)
		}
		enabled := !t.Paused
		t.Enabled = &enabled
		t.State = "监听中"
		if r := m.runs[t.ID]; r != nil {
			r.status(&t)
		}
		if t.Paused {
			t.State = "已暂停"
		} else if m.blocked {
			t.State = "等待重新登录"
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (m *Manager) Apply(action string, t Task) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.syncAccount(); err != nil {
		return err
	}
	if m.owner == "" {
		return errors.New("请先登录")
	}
	if action == "save" {
		t.Name = strings.TrimSpace(t.Name)
		if utf8.RuneCountInString(t.Name) > 80 || strings.ContainsFunc(t.Name, unicode.IsControl) {
			return errors.New("任务名称需为不超过 80 字的单行文本")
		}
		if !filepath.IsAbs(t.Local) || !strings.HasPrefix(t.Remote, "/") || strings.ContainsAny(t.Remote, "\\\x00") {
			return errors.New("请输入绝对路径，云盘目录以 / 开头")
		}
		for _, s := range strings.Split(t.Remote, "/") {
			if s == ".." || s == "." {
				return errors.New("云盘路径不能包含相对目录")
			}
		}
		t.Remote = path.Clean(t.Remote)
		t.Local = filepath.Clean(t.Local)
		if err := validateRoot(t.Local, filepath.Dir(m.client.Store().Path())); err != nil {
			return err
		}
		for rule := range strings.Lines(t.Exclude) {
			if _, err := path.Match(strings.TrimSpace(rule), ""); err != nil {
				return fmt.Errorf("排除规则无效 %s", rule)
			}
		}
		if t.ID == 0 {
			if t.Name == "" {
				t.Name = filepath.Base(t.Local)
			}
			t.Paused = t.Enabled != nil && !*t.Enabled
			res, err := m.db.Exec("INSERT INTO tasks(owner,local,remote,exclude,name,paused) VALUES(?,?,?,?,?,?)", m.owner, t.Local, t.Remote, t.Exclude, t.Name, t.Paused)
			if err != nil {
				return fmt.Errorf("无法创建任务，请检查目标目录是否已使用: %w", err)
			}
			t.ID, err = res.LastInsertId()
			if err != nil {
				return err
			}
			m.start(t)
			return nil
		}
	}
	var old Task
	old.ID = t.ID
	if err := m.db.QueryRow("SELECT local,remote,exclude,paused,name FROM tasks WHERE id=? AND owner=?", t.ID, m.owner).Scan(&old.Local, &old.Remote, &old.Exclude, &old.Paused, &old.Name); err != nil {
		return errors.New("未找到当前账号的任务")
	}
	r := m.runs[t.ID]
	resetIndex := action == "save"
	switch action {
	case "scan", "retry":
		if r == nil {
			return errors.New("请先恢复任务或重新登录")
		}
		if action == "retry" {
			_, err := m.db.Exec("UPDATE files SET due=1 WHERE task=? AND error!=''", t.ID)
			return err
		}
		select {
		case r.scan <- struct{}{}:
		default:
		}
		return nil
	case "save":
		t.Paused = old.Paused
		if t.Enabled != nil {
			t.Paused = !*t.Enabled
		}
		if t.Name == "" {
			t.Name = old.Name
			if t.Name == "" {
				t.Name = filepath.Base(t.Local)
			}
		}
		if t.Local == old.Local && t.Remote == old.Remote && t.Exclude == old.Exclude {
			// 只改名称不打断上传，不清空索引；单独切换启用状态也保留断点。
			if t.Paused == old.Paused && t.Name != old.Name {
				_, err := m.db.Exec("UPDATE tasks SET name=? WHERE id=?", t.Name, t.ID)
				return err
			}
			if t.Paused != old.Paused {
				resetIndex = false
			}
		}
	case "pause", "resume":
		t = old
		t.Paused = action == "pause"
	case "delete":
	default:
		return errors.New("未知操作")
	}
	if r != nil {
		r.cancel()
		<-r.done
		delete(m.runs, t.ID)
	}
	tx, err := m.db.Begin()
	if err == nil {
		defer tx.Rollback()
		if action == "delete" {
			_, err = tx.Exec("DELETE FROM tasks WHERE id=?", t.ID)
		} else {
			_, err = tx.Exec("UPDATE tasks SET local=?,remote=?,exclude=?,paused=?,name=? WHERE id=?", t.Local, t.Remote, t.Exclude, t.Paused, t.Name, t.ID)
			if err == nil && resetIndex {
				_, err = tx.Exec("DELETE FROM files WHERE task=?", t.ID)
			}
		}
		if err == nil {
			err = tx.Commit()
		} else {
			tx.Rollback()
		}
	}
	if err != nil {
		m.start(old)
		return err
	}
	if action != "delete" {
		m.start(t)
	}
	return nil
}

func validateRoot(root, data string) error {
	if networkDrive(root) {
		return errors.New("不能备份网络挂载盘")
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	if !info.IsDir() || !strings.EqualFold(real, root) || protected(data, root) {
		return errors.New("请选择本地目录，不能选择挂载盘、链接或程序数据目录")
	}
	return nil
}
func inside(base, name string) bool {
	rel, err := filepath.Rel(base, name)
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

// 同时排除便携目录和旧目录，避免上传凭据、队列或实时日志。
func protected(data, name string) bool { return inside(data, name) || inside(config.LegacyDir(), name) }
