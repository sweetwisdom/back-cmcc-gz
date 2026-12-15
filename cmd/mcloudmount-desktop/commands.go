package main

import (
	"fmt"
	"os"

	"mcloudmount/internal/logx"
)

const usage = `mCloudMount %s —— 把移动云盘挂载为本地盘符

用法:
  mcloudmount-cli                 启动后台服务与托盘（浏览器访问需先开启）
  mcloudmount-cli --background    后台启动，不打开浏览器
  mcloudmount-cli <命令> [参数]

命令:
  login [-phone 手机号]           短信验证码登录
  logout                          退出登录并清除本机登录信息
  status [-json]                  显示登录与挂载状态
  mount [-drive Z:] [-webdav-only] 前台挂载，按 Ctrl+C 卸载并退出
  umount                          卸载盘符（后台服务运行时通知它卸载）
  ls [路径]                       列出云盘目录，例如 ls /我的文档
  setup-webclient                 优化 Windows WebClient（需管理员权限）
  version                         显示版本
  help                            显示本帮助

数据目录: %s（可用环境变量 MCLOUDMOUNT_HOME 修改）
`

// runCommand 在申请桌面单实例锁之前执行，不创建窗口或启动后台服务。
func runCommand(cmd string, args []string) int {
	defer logx.Close()
	switch cmd {
	case "login":
		return cmdLogin(args)
	case "logout":
		return cmdLogout(args)
	case "status":
		return cmdStatus(args)
	case "mount":
		return cmdMount(args)
	case "umount", "unmount":
		return cmdUmount(args)
	case "ls":
		return cmdLs(args)
	case "setup-webclient":
		return cmdSetupWebClient(args)
	case "version", "--version", "-v":
		fmt.Println("mCloudMount", displayVersion())
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", cmd)
		printUsage()
		return 2
	}
	return 0
}
