package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// 先复制并校验队列，最后发布配置。显式指定的目录不导入其他账号。
func prepare(dir, legacy string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".init-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	dst := filepath.Join(dir, "config.json")
	if _, err = os.Stat(dst); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if os.Getenv("MCLOUDMOUNT_HOME") != "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(legacy, "config.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg *Config
	if err = json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &cfg); err != nil || cfg == nil {
		return fmt.Errorf("旧配置无法解析，请检查 %s", legacy)
	}
	tmp := filepath.Join(stage, "config.json")
	if err = os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	restrictToOwner(tmp)
	if check, e := os.ReadFile(tmp); e != nil || !bytes.Equal(check, raw) {
		return errors.New("配置复制校验失败")
	}
	src := filepath.Join(legacy, "uploads")
	target := filepath.Join(dir, "uploads")
	if _, err = os.Stat(src); err == nil {
		if _, e := os.Stat(target); errors.Is(e, fs.ErrNotExist) {
			copyDir := filepath.Join(stage, "uploads")
			if err = os.CopyFS(copyDir, os.DirFS(src)); err != nil {
				return err
			}
			if err = verifyTree(src, copyDir); err != nil {
				return err
			}
			if err = os.Rename(copyDir, target); err != nil {
				return err
			}
		} else if err = verifyTree(src, target); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if _, err = os.Stat(dst); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(tmp, dst)
}

func verifyTree(src, dst string) error {
	return fs.WalkDir(os.DirFS(src), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("上传目录含特殊文件 %s", name)
		}
		var sum []byte
		for _, root := range []string{src, dst} {
			f, err := os.Open(filepath.Join(root, name))
			if err != nil {
				return err
			}
			h := sha256.New()
			_, err = io.Copy(h, f)
			f.Close()
			if err != nil {
				return err
			}
			if sum != nil && !bytes.Equal(sum, h.Sum(nil)) {
				return fmt.Errorf("队列文件校验失败 %s", name)
			}
			sum = h.Sum(nil)
		}
		return nil
	})
}
