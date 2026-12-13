//go:build !windows

package backup

func networkDrive(string) bool { return false }
