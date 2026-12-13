package backup

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"mcloudmount/internal/cloud"
	"mcloudmount/internal/transfer"
	"mcloudmount/internal/vfs"
)

type runner struct {
	Task
	m          *Manager
	client     *cloud.Client
	writer     transfer.Writer
	ctx        context.Context
	cancel     context.CancelFunc
	done, scan chan struct{}
	auth       atomic.Bool
	mu         sync.Mutex
	active     map[string]*job
	problem    string
	scanning   bool
}
type job struct {
	rel              string
	size, mtime, due int64
	attempt          int
	sent             atomic.Int64
}

func (r *runner) status(t *Task) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.scanning {
		t.State = "扫描中"
	}
	if t.Failed > 0 {
		t.State = "等待重试"
	}
	if r.problem != "" {
		t.Error = r.problem
		t.State = "需要检查"
	}
	for _, j := range r.active {
		t.Active++
		t.State = "上传中"
		t.Total += max(0, j.size)
		t.Done += j.sent.Load()
	}
}
func (r *runner) report(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.problem = err.Error()
	} else {
		r.problem = ""
	}
}
func (r *runner) run() {
	defer close(r.done)
	r.mu.Lock()
	r.active = map[string]*job{}
	r.mu.Unlock()
	var wg sync.WaitGroup
	defer wg.Wait()
	w, err := fsnotify.NewWatcher()
	events := make(chan fsnotify.Event, 1024)
	if err == nil {
		defer w.Close()
		// Windows 的 Add 与事件发送共享监听线程，扫描时也要持续接收事件。
		go func() {
			for {
				select {
				case ev, ok := <-w.Events:
					if !ok {
						return
					}
					select {
					case events <- ev:
						continue
					default:
					}
				case _, ok := <-w.Errors:
					if !ok {
						return
					}
				}
				// 队列溢出或监听异常时合并为一次全量扫描。
				select {
				case r.scan <- struct{}{}:
				default:
				}
			}
		}()
	}
	period := time.NewTicker(30 * time.Minute)
	defer period.Stop()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	scan := func() {
		r.mu.Lock()
		r.scanning = true
		r.mu.Unlock()
		e := r.index(w, r.Local, false)
		if e == nil {
			e = err
		}
		r.report(e)
		r.mu.Lock()
		r.scanning = false
		r.mu.Unlock()
	}
	scan()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-period.C:
			scan()
		case <-r.scan:
			scan()
		case ev := <-events:
			if ev.Op == fsnotify.Chmod {
				continue
			}
			if e := r.index(w, ev.Name, true); e != nil {
				r.report(e)
			}
		case <-tick.C:
			if !r.auth.Load() {
				if e := r.dispatch(&wg); e != nil {
					r.report(e)
				}
			}
		}
	}
}

func (r *runner) ignored(rel string) bool {
	if rel == "." {
		return false
	}
	rel = strings.ToLower(filepath.ToSlash(rel))
	name := path.Base(rel)
	if strings.HasPrefix(name, "~$") || strings.HasPrefix(name, ".~lock.") {
		return true
	}
	for _, ext := range []string{".tmp", ".part", ".crdownload"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	for line := range strings.Lines(r.Exclude) {
		rule := strings.ToLower(strings.TrimSpace(line))
		if ok, _ := path.Match(rule, name); ok {
			return true
		}
		if ok, _ := path.Match(rule, rel); ok {
			return true
		}
	}
	return false
}
func (r *runner) index(w *fsnotify.Watcher, root string, event bool) error {
	data := filepath.Dir(r.m.client.Store().Path())
	if !inside(r.Local, root) || protected(data, root) {
		return nil
	}
	if root == r.Local {
		if err := validateRoot(root, data); err != nil {
			return err
		}
	}
	var problem error
	err := filepath.WalkDir(root, func(name string, d fs.DirEntry, e error) error {
		if r.ctx.Err() != nil {
			return r.ctx.Err()
		}
		rel, err := filepath.Rel(r.Local, name)
		if err != nil {
			return err
		}
		if e != nil {
			if errors.Is(e, fs.ErrNotExist) {
				_, err = r.m.db.Exec("DELETE FROM files WHERE task=? AND rel=?", r.ID, rel)
				return err
			}
			problem = e
			return nil
		}
		if protected(data, name) || r.ignored(rel) || d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		size, mod := int64(-1), int64(0)
		due := time.Now().UnixMilli()
		if d.IsDir() {
			if w != nil {
				if err = w.Add(name); err != nil {
					problem = err
				}
			}
		} else {
			info, err := d.Info()
			if err != nil {
				problem = err
				return nil
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			size, mod = info.Size(), info.ModTime().UnixNano()
			due += 5000
		}
		_, err = r.m.db.ExecContext(r.ctx, `INSERT INTO files(task,rel,size,mtime,due) VALUES(?,?,?,?,?)
ON CONFLICT(task,rel) DO UPDATE SET size=excluded.size,mtime=excluded.mtime,due=excluded.due,attempt=0,error=''
WHERE size!=excluded.size OR mtime!=excluded.mtime OR ?`, r.ID, rel, size, mod, due, event && name == root && size >= 0)
		return err
	})
	if err != nil {
		return err
	}
	return problem
}

func (r *runner) dispatch(wg *sync.WaitGroup) error {
	rows, err := r.m.db.QueryContext(r.ctx, "SELECT rel,size,mtime,due,attempt FROM files WHERE task=? AND due>0 AND due<=? ORDER BY due LIMIT 6", r.ID, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		j := new(job)
		if err = rows.Scan(&j.rel, &j.size, &j.mtime, &j.due, &j.attempt); err != nil {
			return err
		}
		r.mu.Lock()
		if r.active[j.rel] != nil {
			r.mu.Unlock()
			continue
		}
		select {
		case r.m.slots <- struct{}{}:
		default:
			r.mu.Unlock()
			return nil
		}
		r.active[j.rel] = j
		r.mu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e := r.process(j); e != nil {
				r.report(e)
			}
			r.mu.Lock()
			delete(r.active, j.rel)
			r.mu.Unlock()
			<-r.m.slots
		}()
	}
	return rows.Err()
}

func (r *runner) process(j *job) error {
	sum, err := r.upload(j)
	if r.ctx.Err() != nil {
		return nil
	}
	if cloud.IsKind(err, cloud.KindAuth) {
		r.auth.Store(true)
		return nil
	}
	if err != nil {
		delay := min(30*time.Minute, 5*time.Second<<min(j.attempt, 9))
		_, e := r.m.db.Exec("UPDATE files SET error=?,attempt=attempt+1,due=? WHERE task=? AND rel=? AND due=?", err.Error(), time.Now().Add(delay).UnixMilli(), r.ID, j.rel, j.due)
		return e
	}
	_, err = r.m.db.Exec("UPDATE files SET hash=?,due=0,attempt=0,error='' WHERE task=? AND rel=? AND due=?", sum, r.ID, j.rel, j.due)
	if err == nil && sum != "" {
		_, err = r.m.db.Exec("UPDATE tasks SET last=? WHERE id=?", time.Now().UnixMilli(), r.ID)
	}
	return err
}
func (r *runner) upload(j *job) (string, error) {
	name := filepath.Join(r.Local, j.rel)
	real, err := filepath.EvalSymlinks(name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(real, name) || networkDrive(name) || !inside(r.Local, name) || protected(filepath.Dir(r.m.client.Store().Path()), name) {
		return "", errors.New("已跳过链接或非本地目录")
	}
	remote := path.Join(r.Remote, filepath.ToSlash(j.rel))
	if j.size < 0 {
		_, err := r.ensure(remote)
		return "dir", err
	}
	stable := func() error {
		info, err := os.Stat(name)
		if err != nil {
			return err
		}
		if info.Size() != j.size || info.ModTime().UnixNano() != j.mtime {
			if err = r.index(nil, name, true); err != nil {
				return err
			}
			return errors.New("文件仍在写入")
		}
		return nil
	}
	if err = stable(); err != nil {
		return "", err
	}
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, cancelReader{r.ctx, f}); err != nil {
		return "", err
	}
	if err = stable(); err != nil {
		return "", err
	}
	sum := fmt.Sprintf("%x", h.Sum(nil))

	parent, err := r.ensure(path.Dir(remote))
	if err != nil {
		return "", err
	}
	err = r.writer.Put(r.ctx, parent, path.Base(remote), remote, f, j.size, sum, true, j.sent.Store)
	if e := stable(); e != nil {
		return "", e
	}
	return sum, err
}

func (r *runner) ensure(dir string) (string, error) {
	r.m.dirMu.Lock()
	defer r.m.dirMu.Unlock()
	id := cloud.RootID
	for _, part := range vfs.Split(dir) {
		item, ok, err := r.writer.Index.Lookup(r.ctx, id, part)
		if err != nil {
			return "", err
		}
		if !ok {
			created, err := r.client.CreateFolder(r.ctx, id, part)
			if err != nil {
				return "", err
			}
			if created.ID == "" || created.Name != part {
				return "", fmt.Errorf("未能创建目录 %s", dir)
			}
			item = vfs.Entry{ID: created.ID, ParentID: id, Name: part, IsDir: true}
			r.writer.Index.Added(item)
		}
		if !item.IsDir {
			return "", fmt.Errorf("%s 已有同名文件", part)
		}
		id = item.ID
	}
	return id, nil
}

type cancelReader struct {
	ctx  context.Context
	file *os.File
}

func (c cancelReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.file.Read(p)
}
