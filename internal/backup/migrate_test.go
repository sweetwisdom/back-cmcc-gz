package backup

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskNameAndEnabledState(t *testing.T) {
	_, client := fixture(t)
	m, err := Open(client)
	check(t, err)
	defer m.Close()
	off, on := false, true
	local := t.TempDir()
	check(t, m.Apply("save", Task{Name: "  工作资料  ", Local: local, Remote: "/named", Enabled: &off}))
	tasks, err := m.List()
	check(t, err)
	task := tasks[0]
	if task.Name != "工作资料" || !task.Paused || task.Enabled == nil || *task.Enabled {
		t.Fatalf("created=%+v", task)
	}
	if len(m.runs) != 0 {
		t.Fatal("disabled task started")
	}
	_, err = m.db.Exec("INSERT INTO files(task,rel,size,mtime,hash,due) VALUES(?, 'keep.txt',1,1,'keep-hash',0)", task.ID)
	check(t, err)
	task.Name = "重要资料"
	check(t, m.Apply("save", task))
	var hash string
	check(t, m.db.QueryRow("SELECT hash FROM files WHERE task=?", task.ID).Scan(&hash))
	if hash != "keep-hash" {
		t.Fatal("renaming reset file index")
	}
	// 老客户端未传 Enabled 时，不应把已关闭的任务启用。
	check(t, m.Apply("save", Task{ID: task.ID, Local: local, Remote: task.Remote, Name: task.Name}))
	tasks, err = m.List()
	check(t, err)
	if !tasks[0].Paused {
		t.Fatal("legacy save enabled task")
	}
	task.Enabled = &on
	check(t, m.Apply("save", task))
	tasks, err = m.List()
	check(t, err)
	if tasks[0].Paused || tasks[0].Name != "重要资料" || len(m.runs) != 1 {
		t.Fatalf("enabled=%+v", tasks[0])
	}
	check(t, m.Apply("pause", task))
	tasks, err = m.List()
	check(t, err)
	if !tasks[0].Paused || tasks[0].Name != "重要资料" {
		t.Fatal(tasks[0])
	}
	bad := task
	bad.Name = strings.Repeat("字", 81)
	if m.Apply("save", bad) == nil {
		t.Fatal("long task name accepted")
	}
	bad.Name = "多行\n名称"
	if m.Apply("save", bad) == nil {
		t.Fatal("multiline task name accepted")
	}
}

func TestMigrateLegacyTaskNames(t *testing.T) {
	_, client := fixture(t)
	path := filepath.Join(filepath.Dir(client.Store().Path()), "backup.db")
	db, err := sql.Open("sqlite", path)
	check(t, err)
	_, err = db.Exec(`CREATE TABLE tasks(id INTEGER PRIMARY KEY AUTOINCREMENT,owner TEXT,local TEXT,remote TEXT COLLATE NOCASE,exclude TEXT,paused INTEGER DEFAULT 0,last INTEGER DEFAULT 0,UNIQUE(owner,remote));`)
	check(t, err)
	local := t.TempDir()
	_, err = db.Exec("INSERT INTO tasks(owner,local,remote,exclude,paused,last) VALUES(?,?,?,'',1,1234)", identity(client.Store().Account()), local, "/legacy")
	check(t, err)
	check(t, db.Close())
	m, err := Open(client)
	check(t, err)
	tasks, err := m.List()
	check(t, err)
	if len(tasks) != 1 || tasks[0].Name != filepath.Base(local) || !tasks[0].Paused || tasks[0].Last != 1234 {
		t.Fatal(tasks)
	}
	tasks[0].Name = "旧任务新名称"
	check(t, m.Apply("save", tasks[0]))
	check(t, m.Close())
	m, err = Open(client)
	check(t, err)
	defer m.Close()
	tasks, err = m.List()
	check(t, err)
	if tasks[0].Name != "旧任务新名称" || !tasks[0].Paused || tasks[0].Last != 1234 {
		t.Fatal(tasks)
	}
	// 旧版显式列查询仍可读取升级后的表。
	var oldLocal string
	check(t, m.db.QueryRow("SELECT local FROM tasks WHERE id=?", tasks[0].ID).Scan(&oldLocal))
	if oldLocal != local {
		t.Fatal(oldLocal)
	}
}
