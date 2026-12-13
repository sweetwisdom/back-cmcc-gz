package backup

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
)

func networkDrive(root string) bool {
	v := filepath.VolumeName(root)
	p, err := windows.UTF16PtrFromString(v + "\\")
	return err != nil || strings.HasPrefix(v, "\\") || windows.GetDriveType(p) == windows.DRIVE_REMOTE
}
