# mCloudMount

把**中国移动云盘**挂载为 Windows 本地盘符（默认 `Z:`）的小工具。手机号 + 短信验证码登录，挂载后可以在资源管理器里像本地磁盘一样浏览、打开、复制、改名和删除云盘文件。

MyGo 桌面窗口，React + Ant Design + Lucide 界面，前端内嵌于 exe。Windows 11 可直接运行；Windows 10 需安装 Microsoft WebView2 Runtime。

[下载最新版本](../../releases/latest) · [更新日志](CHANGELOG.md)

## 功能

- **自动备份**：多个本地目录单向备份到个人云盘，无需挂载或安装额外驱动。
- **挂载为盘符**：在本机启动 WebDAV 服务，再通过 Windows 自带的 WebClient 映射为盘符
- **桌面工作台**：登录、挂载/卸载、文件管理（浏览、上传、下载、新建文件夹、重命名、删除）、设置与运行日志
- **可选浏览器面板**（`http://127.0.0.1:8390`）：默认关闭，需在桌面「设置 → 允许浏览器访问」中开启；与桌面共用界面
- **托盘图标**：左键打开面板，右键挂载/卸载、打开盘符、退出；图标颜色显示状态（绿＝已挂载，橙＝处理中，红＝出错）
- **开机自启**与**启动时自动挂载**（开机时网络未就绪会自动重试）
- **一键优化 WebClient**：把 Windows 默认 50 MB 的单文件上限提高到 4 GB，并设为自动启动（需要一次管理员授权）
- **后台上传**：复制到盘符的文件先保存在本机、立即完成复制，再在后台上传到云盘；失败自动重试，退出程序后下次启动继续（面板「概览」可查看进度）
- 秒传（内容相同的文件不重复上传）、大文件分片上传、按需读取（Range），中文文件名
- 健康检查：盘符被意外断开时自动重新映射
- 命令行工具：适合脚本与排查问题

## 下载与使用

1. 从 [Releases](../../releases) 下载 `mcloudmount-<版本>-desktop-windows-amd64.zip`，解压到当前用户可写的目录。
2. 双击 `mcloudmount.exe`，打开桌面工作台。
3. 输入手机号 → 获取验证码 → 登录。
4. 点击「挂载到 Z:」。挂载成功后在资源管理器中打开 `Z:` 即可。
5. 若概览页提示「建议优化 Windows WebClient 设置」，点击「一键优化」，在弹出的 UAC 窗口中确认。

关闭桌面窗口会隐藏到托盘，备份继续；点击托盘或再次启动会恢复窗口。要退出请在托盘菜单或工作台左下角点击「退出程序」，盘符会先被卸载。

开机自启或使用 `--background` 时，第一次打开工作台才会创建 WebView2。窗口最小化或隐藏后停止界面轮询并切换到低内存模式，30 秒后尝试挂起页面。有面板上传或下载时会延后检查。恢复窗口时立即刷新，自动备份与 WebDAV 独立运行。

> **CLI 用户请保留两个 EXE。** 自 1.2.0 起，`mcloudmount-cli.exe` 调用同目录的 `mcloudmount.exe` 执行命令。升级时请一起替换，保留 `data` 目录。

## 自动备份

登录后进入「自动备份」→「新建任务」。选择本地文件夹，浏览云盘或直接填写目标路径，例如 `D:\工作资料` → `/电脑备份/工作资料`。目标目录会自动创建。请为每个任务使用独立、互不嵌套的目标目录。

每个任务可设置名称，列表和编辑页均提供启用开关。关闭任务会暂停扫描和上传，保留文件与待传记录；重新启用后补传。旧任务默认显示本地文件夹名，可直接编辑。

- 新建、恢复和启动时递归扫描，包含空目录。运行中监听文件变化，每 30 分钟补扫，监听异常时立即补扫。关闭程序后停止备份，重新启动会补传。
- 默认跳过 Office 临时文件、`.tmp`、`.part`、`.crdownload`、符号链接、程序数据目录和网络挂载盘。每行可填写一个文件名或相对路径规则，如 `*.log`、`缓存`、`输出/*.zip`，不区分大小写，`*` 和 `?` 不跨目录。
- 文件变动后等待 5 秒，复核大小及修改时间，变化文件计算 SHA-256。相同内容跳过，同名异内容以本地为准，先上传临时文件再替换，失败时尝试恢复旧文件。**删除、移动、重命名本地文件均保留云端旧路径**。删除任务仅移除任务和索引。
- 全局最多并发 3 项。失败逐步延长重试间隔，最长 30 分钟。可手动扫描或重试。任务按账号隔离，令牌失效后需重新登录原账号。暂停的任务需手动恢复。
- 这是本地增量备份。仅在云端删除或改动文件不会触发本地监听。需要重新核对整个目录时可编辑并重新保存任务。

## 命令行

在解压目录打开终端。使用 `mcloudmount-cli --help` 查看命令，使用 `mcloudmount-cli --version` 核对版本。普通子命令无需提前启动桌面程序，也不会打开界面。

```
mcloudmount.exe                  启动桌面工作台
mcloudmount.exe --background     后台启动（开机自启使用，不显示窗口）
mcloudmount-cli login [-phone 号码]   短信验证码登录
mcloudmount-cli logout               退出登录并清除本机登录信息
mcloudmount-cli status [-json]       显示登录与挂载状态
mcloudmount-cli mount [-drive Y:] [-webdav-only]
                                 前台挂载，Ctrl+C 卸载并退出
mcloudmount-cli umount               卸载盘符（后台服务运行时会通知它卸载）
mcloudmount-cli ls [路径]            列出云盘目录，例如 ls /我的文档
mcloudmount-cli setup-webclient      优化 WebClient 设置（需管理员权限）
mcloudmount-cli version
```

## 配置与日志

GUI 与 CLI 共用 exe 所在目录下的 `data\`，与启动时的工作目录无关。也可用 `MCLOUDMOUNT_HOME` 显式指定数据目录，此时不自动导入旧版数据。数据目录必须可写。

- `backup.db`：SQLite 任务、文件索引、哈希及重试记录
- `tmp\`：临时文件
- `config.json`：登录信息与设置（与旧版 Python 实现兼容，可直接沿用登录态）
- `%APPDATA%\mCloudMount\logs\mcloudmount.log`：运行日志（2 MB 滚动，保留 2 份）
- `uploads\`：后台上传队列（尚未传到云盘的文件副本）；多次重试仍失败的文件保存在 `uploads\<账号>\failed\`

常用设置都可以在「设置」页修改：盘符、WebDAV 端口、开机自启、自动挂载及浏览器访问。`web_access` 默认 false；面板端口 `panel_port`（默认 8390）只能在 `config.json` 中修改。`panel-session` 是当前进程为 CLI 创建的临时会话令牌，正常退出删除，请勿分享。

### 迁移与回滚

升级前退出旧程序。首次启动若没有便携配置，会从 `%APPDATA%\mCloudMount\` 复制配置和上传队列，校验后启用，保留旧数据。已有便携配置不会被覆盖。配置含登录凭据，请勿分享 data 目录。

移动程序时先完全退出，再连同整个 data 目录一起复制。任务中的本地路径仍为绝对路径，换盘后需检查。回滚时退出新版本，使用原版 exe 和保留的旧目录。旧版不会读取新任务，新版期间的配置变化不会自动回写。为避免重复上传，请先核对旧队列。

## 常见问题

**挂载失败 / 提示找不到网络路径**
确认 WebClient 服务存在并可启动（`services.msc` → WebClient）。Windows Server 需要先安装「WebDAV 重定向程序」功能。也可以在面板中点击「一键优化」。

**复制大文件时提示文件大小超出限制**
Windows WebClient 默认限制单个文件 50 MB。点击「一键优化」后，卸载并重新挂载即可。WebClient 的硬上限约为 4 GB；更大的文件请通过面板的上传功能或官方客户端上传。

**复制完成了，但云盘网页/手机上还看不到文件**
文件在后台上传，面板「概览」的「后台上传」卡片显示进度和重试情况。上传完成前，盘符里看到的是本机副本；请不要在上传完成前删除 `uploads` 目录。

**盘符被占用**
在「设置 → 挂载 → 盘符」中换一个未使用的盘符。

**资源管理器里看不到刚在别处修改的文件**
目录列表有短暂缓存，按 F5 刷新即可；通过控制面板做的修改会立即生效。

**本机 WebDAV 连接被拒绝**

登录后在「设置 → 盘符与 WebDAV」点击「启动 WebDAV」，等状态变为「运行中」，复制 WebDAV 地址（默认 `http://127.0.0.1:8380/`）给本机客户端。也可以从概览页「仅启动 WebDAV」。单独启动不映射盘符，退出程序后服务停止。挂载盘符会自动启动 WebDAV。

如果客户端提示 401，请核对 WebDAV 用户名与密码。修改前先停止 WebDAV 或卸载盘符，编辑后点击「保存并启动 WebDAV」，再更新客户端凭据。需要从独立服务切换到盘符时，先停止服务再挂载。

浏览器面板地址可在「设置 → 启动与访问」复制（默认 `http://127.0.0.1:8390/`）。浏览器访问默认关闭，开启并保存后生效，和 WebDAV 启停互相独立。

## 安全说明

- 所有服务只监听 `127.0.0.1`，并校验 `Host`/`Origin` 头，防止网页通过 DNS 重绑定或跨站请求操作本机服务。
- WebDAV 使用随机生成的密码与 Digest 认证；映射盘符时通过 Windows API 传递密码，不出现在命令行中。
- 登录令牌只保存在本机配置文件中。
- 浏览器访问默认关闭。桌面使用每次启动更换的随机本机会话；关闭浏览器访问不会影响桌面或 CLI。

## 开发

需要 Go 1.27.3 或更新版本、Node.js 24 和 pnpm 12.21.0。MyGo 固定为 v1.0.0-beta.12。

```bash
pnpm --dir frontend install --frozen-lockfile
go tool mygo generate               # 生成原生方法与事件的 TypeScript 客户端
pnpm --dir frontend build           # 构建 React，嵌入 Go 前必须执行
go test -race ./...                 # 全部测试（使用内存模拟云盘，不访问网络）
GOOS=windows go vet ./...
./build.sh                          # 交叉编译 Windows amd64 到 dist/
```

Windows 上可运行 `.\build.ps1`。每次构建同时交付可直接运行的 `dist/mcloudmount-desktop-windows-amd64/` 文件夹和 `dist/mcloudmount-<版本>-desktop-windows-amd64.zip`，文件夹内双击 `mcloudmount.exe` 即可。打包时排除 data。推送 `v*` 标签时，GitHub Actions 会自动构建并发布 Release。

发布前在 `mygo.json` 中设置语义化版本号 `X.Y.Z` 并更新 [更新日志](CHANGELOG.md)。构建时从该文件读取版本，GitHub Actions 会校验发布标签 `vX.Y.Z`。Windows 文件资源分别由 MyGo 和锁定版本的 go-winres 生成。架构、开发与回滚细节见 [桌面迁移说明](docs/desktop-migration.md)。

### 目录结构

```
cmd/mcloudmount-desktop  MyGo 工作台、托盘和命令行处理
cmd/mcloudmount      轻量控制台启动器
frontend            React + TypeScript + Ant Design + Lucide
internal/apphost    桌面与 CLI 共用的后台服务生命周期
internal/cloud       移动云盘接口：登录、签名与传输加密、列表、上传、下载
internal/config      配置文件读写（兼容旧版格式）
internal/vfs         路径 ↔ 文件 ID 映射与目录缓存
internal/davfs       把云盘实现为 WebDAV 文件系统（暂存上传、空文件延迟、一致性等待）
internal/davserver   WebDAV 服务（Digest/Basic 认证、Host 校验、Windows 兼容处理）
internal/service     挂载流程编排与健康检查
internal/panel       控制面板（HTTP API + 内嵌网页）
internal/platform    Windows 相关：映射盘符、WebClient、开机自启、UAC 提权
internal/icon        运行时绘制的程序图标
internal/logx        日志（内存缓冲 + 滚动文件）
```

## 免责声明

本项目与中国移动无关，仅供个人学习与使用。云盘接口未公开，可能随时变化。请遵守云盘服务条款。

## 许可证

[MIT](LICENSE)
