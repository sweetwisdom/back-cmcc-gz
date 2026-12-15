// mcloudmount-cli 是控制台启动器。业务命令在同目录的桌面程序内执行。
package main

import (
	"os"
	"os/signal"
	"path/filepath"
)

func main() {
	self, err := os.Executable()
	if err != nil {
		fail(err)
	}
	target := filepath.Join(filepath.Dir(self), "mcloudmount.exe")
	// 防止启动器被误命名为主程序后不断启动自身。
	if src, err := os.Stat(self); err == nil {
		if dst, err := os.Stat(target); err == nil && os.SameFile(src, dst) {
			fail(os.ErrInvalid)
		}
	}
	// Windows 将 Ctrl+C 发给共享控制台的两个进程。等待主程序完成卸载。
	signal.Notify(make(chan os.Signal, 1), os.Interrupt)
	child, err := os.StartProcess(target, append([]string{target, "--cli"}, os.Args[1:]...), &os.ProcAttr{
		Files: []*os.File{os.Stdin, os.Stdout, os.Stderr},
	})
	if err != nil {
		fail(err)
	}
	state, err := child.Wait()
	if err != nil {
		fail(err)
	}
	os.Exit(state.ExitCode())
}

func fail(err error) {
	_, _ = os.Stderr.WriteString("无法运行 mCloudMount，请将 mcloudmount-cli.exe 和 mcloudmount.exe 放在同一目录。\n" + err.Error() + "\n")
	os.Exit(1)
}
