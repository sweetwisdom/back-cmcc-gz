package config

import "os"

// WritePrivateFile 写入仅供当前用户访问的文件，沿用配置文件的权限保护。
func WritePrivateFile(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	restrictToOwner(path)
	return nil
}
