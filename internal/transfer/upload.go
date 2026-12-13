// Package transfer 提供挂载和备份共用的云端安全替换。
package transfer

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"mcloudmount/internal/cloud"
	"mcloudmount/internal/config"
	"mcloudmount/internal/vfs"
)

const (
	tmpPrefix    = "__mcm_tmp_"
	backupPrefix = "__mcm_bak_"
)

type Writer struct {
	Cloud interface {
		Rename(context.Context, string, string) error
		Trash(context.Context, []string) error
		Upload(context.Context, cloud.UploadRequest) (cloud.UploadResult, error)
	}
	Index *vfs.FS
	Wait  time.Duration
}

// Retry 重试因服务端最终一致性导致的冲突/找不到。
func Retry(ctx context.Context, wait time.Duration, op func() error) error {
	deadline := time.Now().Add(wait)
	delay := 200 * time.Millisecond
	for {
		err := op()
		if err == nil {
			return nil
		}
		if !(cloud.IsKind(err, cloud.KindConflict) || cloud.IsKind(err, cloud.KindNotFound)) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		if delay < 2*time.Second {
			delay *= 2
		}
	}
}

// Put 把暂存内容上传为 parent/name；同名异内容时安全替换旧文件。
func (f *Writer) Put(ctx context.Context, parentID, name, display string, src io.ReaderAt, size int64, sum string, replace bool, progress func(int64)) error {
	found, ok, err := f.Index.Lookup(ctx, parentID, name)
	if err != nil {
		return err
	}
	var existing *vfs.Entry
	if ok {
		if found.IsDir {
			return fmt.Errorf("已存在同名文件夹 %q", found.Name)
		}
		if !replace {
			return nil // 新建空文件，但云端已有同名文件（例如被其他客户端创建）
		}
		if found.Size == size && found.Hash != "" && strings.EqualFold(found.Hash, sum) {
			slog.Info("内容未变化，跳过上传", "path", display)
			return nil
		}
		existing = &found
	}

	parent := vfs.Entry{ID: parentID}
	start := time.Now()
	uploadName := name
	if existing != nil {
		uploadName = tmpPrefix + config.RandomString(8) + "_" + name
	}
	res, err := f.Cloud.Upload(ctx, cloud.UploadRequest{ParentID: parent.ID, Name: uploadName, Size: size, SHA256: sum, Source: src, Progress: progress})
	if err != nil {
		return err
	}
	newEntry := vfs.Entry{ID: res.FileID, ParentID: parent.ID, Name: res.Name, Size: size, Mod: time.Now(), Created: time.Now(), Hash: sum}
	if existing == nil && res.Name != name {
		// 缓存里没有、云端却已有同名文件（被自动改名）：按替换处理
		f.Index.Invalidate(parent.ID)
		old, ok, lerr := f.Index.Lookup(ctx, parent.ID, name)
		if lerr == nil && ok && !old.IsDir && old.ID != res.FileID {
			existing = &old
		} else {
			f.Index.Added(newEntry)
			return fmt.Errorf("云端自动改名为 %q，未写入目标 %q", res.Name, name)
		}
	}
	if existing != nil {
		if err := f.swapIn(ctx, parent, name, newEntry, *existing); err != nil {
			return err
		}
	} else {
		f.Index.Added(newEntry)
	}
	mode := "上传"
	if res.Rapid {
		mode = "秒传"
	}
	slog.Info(mode+"完成", "path", display, "size", size, "elapsed", time.Since(start).Round(time.Millisecond))
	return nil
}

// swapIn 用 newEntry 替换 old：旧文件改为备份名 -> 新文件改为目标名 -> 删除备份。
// 任一步失败都会尽量还原旧文件并清理新上传的临时文件。
func (f *Writer) swapIn(ctx context.Context, parent vfs.Entry, name string, newEntry, old vfs.Entry) error {
	bg := context.WithoutCancel(ctx)
	backup := backupPrefix + config.RandomString(8) + "_" + name
	if err := f.Cloud.Rename(ctx, old.ID, backup); err != nil {
		f.discard(bg, newEntry)
		return err
	}
	err := Retry(bg, f.Wait, func() error { return f.Cloud.Rename(bg, newEntry.ID, name) })
	if err != nil {
		if rerr := f.Cloud.Rename(bg, old.ID, old.Name); rerr != nil {
			slog.Error("替换失败且无法还原旧文件，旧内容保留为备份", "backup", backup, "error", rerr)
		}
		f.discard(bg, newEntry)
		f.Index.Invalidate(parent.ID)
		return err
	}
	if terr := f.Cloud.Trash(bg, []string{old.ID}); terr != nil {
		slog.Warn("新文件已生效，但旧文件备份未能移入回收站", "backup", backup, "error", terr)
	}
	f.Index.Removed(old)
	newEntry.Name = name
	f.Index.Added(newEntry)
	return nil
}

func (f *Writer) discard(ctx context.Context, e vfs.Entry) {
	if err := f.Cloud.Trash(ctx, []string{e.ID}); err != nil {
		slog.Warn("无法清理失败上传的临时文件", "name", e.Name, "error", err)
	}
}
