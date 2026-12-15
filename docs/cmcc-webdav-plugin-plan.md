# 中国移动云盘 WebDAV 插件实施计划

2026-12-15 · go-plugin 方案 · 待实施 · 仓库 `back-cmcc-gz` · 对接 `dav-sync`

## 背景和目标

云栈备份已有文件管理、任务、增量索引和备份调度。本仓库交付一个独立 Go 程序，负责短信登录、账号会话、移动云盘 API 和本机 WebDAV。用户在云栈备份完成登录后，能浏览、上传、下载和备份，插件不需要 WebView2、盘符、自己的配置页或备份数据库。

首版目标为 Windows x64，优先完成一个账号的完整流程。每份配置隔离，暂不提供同账号多实例并发写入、插件市场、自动更新、扫码或 OAuth。保留桌面版、CLI、原配置目录和上传队列，不迁移旧任务，不改仓库名。两套程序不要同时向同一个备份目录写入。

## 现状与切入点

| 现有代码 | 复用范围与需要处理的差异 |
| --- | --- |
| [CLI](../cmd/mcloudmount-desktop/cli.go) 与 [挂载服务](../internal/service/service.go) | 现有 `mount -webdav-only` 可验证读写协议，但命令依赖桌面二进制、打印凭据、固定端口，不能直接作为插件进程 |
| [登录](../internal/cloud/login.go) 与 [配置](../internal/config/config.go) | 已有手机号、验证码校验及登录协议协商。SaveLogin 先保存再协商，现有 Store 默认明文 JSON，需独立加密存储与失败清理 |
| [WebDAV 服务](../internal/davserver/server.go) | 已有认证、Host 校验、监听及 Addr()。底层支持系统分配端口，挂载服务拒绝端口 0。插件直接组合底层包 |
| [写入句柄](../internal/davfs/write.go) 与 [队列](../internal/davfs/queue.go) | Close 当前将文件放入后台队列，空文件还会延迟创建。仅把 queueDir 置空仍会异步写入 |
| [安全替换](../internal/transfer/upload.go) 与 [云上传](../internal/cloud/upload.go) | 复用 SHA-256、秒传、分片、上传完成和替换恢复。现有 replace=false 遇到同名直接返回 nil，自动改名分支还可能转为替换，不能用作“仅新建” |

**首个可验证里程碑**是模拟云端阻塞 PUT。阻塞期间客户端不能收到成功，放行后可用独立云端读取验证内容。先用这条测试证明备份写入可信，再做打包。

## 两个仓库共同遵守的 v1 约定

控制通道采用 [HashiCorp go-plugin v1.8.0](https://pkg.go.dev/github.com/hashicorp/go-plugin@v1.8.0) 和 Go `net/rpc`。文件操作只走 WebDAV，配置页面由宿主通过 JSON Schema、RJSF 和 Ant Design 渲染。运行时只需宿主与独立插件 EXE。首版只启用 `plugin.ProtocolNetRPC`，无需编写传输协议或生成 Protobuf 代码。

### 共享 SDK 与版本

- 宿主 H0 负责在 `dav-sync/sdk/` 建立独立 Go module，建议路径为 `github.com/sweetwisdom/dav-sync/sdk`。保留两个应用的根模块名。SDK 只包含接口、导出类型、业务错误、握手参数、RPC 双端适配和契约测试，不依赖 MyGo、云盘业务或宿主内部包。
- 宿主可以用仓库内相对路径 `replace … => ./sdk`。双方本地联调使用临时 Go workspace 引入两个根模块和 SDK，禁止提交本机绝对路径。独立构建时插件固定已发布的 SDK 子模块版本，例如标签 `sdk/v0.1.0` 对应依赖版本 `v0.1.0`。发布前验证脱离工作区可构建。
- 统一注册名 `storage`，共享 `HandshakeConfig`。首版 `ProtocolVersion=1` 与清单 `apiVersion=1` 对齐。业务版本 `version` 单独管理。MagicCookie 用于识别启动方式。可执行文件可信性由宿主校验，控制连接由 AutoMTLS 保护。
- 接口以宿主计划本节为基准。SDK 实现后以指定版本的类型和双端测试为准。新增可选字段保持兼容，破坏性变更升级协议版本，同时更新清单、样例与两份计划。

### 进程和数据边界

| 项目 | 约定 |
| --- | --- |
| 包 | 宿主 EXE 旁的 `plugins/cmcc/` 包含 `plugin.json`、`cmcc-webdav.exe`、`icon.png`。首版只加载可信随包插件，读取清单不启动程序 |
| 启动 | 宿主把绝对路径构造的未启动 `exec.Cmd` 交给 `plugin.NewClient`，经 `Client()` 和 `Dispense("storage")` 取得 SDK 接口。插件调用 `plugin.Serve`。握手输出由框架管理，日志脱敏，命令行和环境变量不传业务凭据 |
| 控制 | Windows 下由框架建立本机 TCP 控制连接，启用 `AutoMTLS` 和基于可信 SHA-256 的 `SecureConfig`，不启用 Reattach。框架占用的控制端口和 WebDAV 端口独立 |
| 文件 | 本机 WebDAV + Basic，插件绑定 `127.0.0.1:0`，每次重新监听轮换随机密码。宿主 Go 后端仅在内存持有实际地址和凭据。控制通道的 mTLS 不覆盖 WebDAV |
| 身份 | 每个 profileId 最多一个进程。connectionId 是宿主连接 ID，profileId 是宿主生成的 32 位小写十六进制随机目录名，accountKey 由稳定云端用户 ID 派生。端口不参与账号判定 |
| 数据 | 插件只在 `%APPDATA%\CloudVault\plugins\cmcc\profiles\<profileId>\` 存储登录态和临时文件。双方各自从当前用户目录推导路径。导入文件、网页和清单不能指定数据路径 |

### 共享接口

下列接口供宿主和插件业务代码使用。SDK 中的 `plugin.Plugin` 适配器实现 Server 和 Client，负责转为 `net/rpc` 要求的 `Method(args, *reply) error`。SDK 传输结构使用导出字段，保持静态类型。

```go
type StoragePlugin interface {
    Info() (PluginInfo, error)
    Initialize(InitConfig) error
    Status() (PluginStatus, error)
    Action(ActionRequest) (ActionResult, error)
    Start(StartRequest) (WebDAVEndpoint, error)
    Stop() error
    Logout() error
}

type ActionRequest struct {
    Name   string
    Params map[string]string
}
```

| 方法 | 参数和返回值 | 约束 |
| --- | --- | --- |
| `Info` | PluginInfo 含 ID、Version、APIVersion | 仅在握手后调用，须与已验证清单相符 |
| `Initialize` | InitConfig 含 ProfileID | 每实例绑定一次，禁止中途换目录 |
| `Status` | State、AccountKey、MaskedPhone | 状态为 signed_out、ready、running 或 expired。无账号时标识为空，永不返回密码 |
| `Action("send_sms")` | Params 只含 phone，返回 RetryAfterSec | 仅由用户主动触发，倒计时单位为秒 |
| `Action("login")` | Params 含 phone、code，返回 AccountKey、MaskedPhone | 仅在新草稿登录，验证码保持字符串，登录态由插件加密保存 |
| `Start` | StartRequest 含 AccountKey，返回 URL、Username、Password | 仅在账号匹配后监听，同实例重复启动返回当前会话 |
| `Stop` | 无业务参数 | 关闭 WebDAV，保留登录态。可重复调用 |
| `Logout` | 无业务参数 | 停止服务并清除此配置的本地登录态。可重复调用，不删除云文件 |

表内 Action 名是 `ActionRequest.Name`。宿主和插件都按动作白名单校验参数，首版只允许上表两项。前端只调用受限 MyGo 绑定。文件内容、云盘令牌和云端原始响应禁止经通用动作传递。

### 错误与退出

- `net/rpc` 会把服务端方法返回的非空错误转为文本，且不交付正常 reply。SDK 用 reply 中的可选 `Fault{Code, Message, RetryAfterSec}` 传业务失败，线上的 RPC 方法此时返回 nil，客户端适配器还原为有类型的 Go 错误。连接中断等传输错误独立处理。
- 统一业务码为 `auth_required`、`account_mismatch`、`rate_limited`、`upstream_error`、`incompatible_version`、`profile_busy` 和 `invalid_argument`。限流可附等待秒数。日志只记录调用名、耗时和错误类别。
- 建议启动握手、初始化各 5 秒，短信、登录、启动 WebDAV 各 60 秒，停止等待 30 秒。框架的 StartTimeout 只约束启动环节。SDK 适配器为调用设置有界等待，插件侧另设操作超时。宿主超时不能证明云端未执行，禁止自动重发短信或重放写入。
- 正常退出先停调度并处理在途操作，再调用 `Stop()`，最终由宿主调用框架 `Client.Kill()` 回收实例。握手或初始化失败也要回收。插件在 Serve 返回时释放资源。异常退出另做 Windows 进程回收验证，进程崩溃不能依赖清理回调。

### 文件操作与完成条件

- 连接检查用 PROPFIND Depth 0，目录用 Depth 1，创建用 MKCOL，增量检查用 HEAD，下载用 GET，删除用 DELETE，上传直接 PUT 到目标名。首版不依赖 MOVE、盘符或 Windows WebClient。
- PUT 新建成功返回 201，覆盖或确认内容相同返回 204。收到本地副本、进入队列、202 Accepted 均不可计为备份成功。零字节文件遵循相同规则。
- `If-None-Match: *` 表示仅新建。目标已存在返回 412，禁止替换。上游无法保证安全时返回明确失败，保留原件。
- 401 表示本机凭据错误。云端登录失效返回 503 并带 `X-Plugin-Error: auth_required`，上游故障用 502/504，本机暂存空间不足用 507。取消、超时、进程退出或结果未知均不得推进增量索引。

## 插件实施步骤

### P0　冻结样例，建立基线

- [ ] 与宿主 H0 核对清单、SDK 版本、动作和 HTTP 响应。用下方清单和脱敏输入作为双方的测试样例。SDK 由宿主维护，插件实现其 StoragePlugin 接口。等待 SDK 期间可先独立验证 P2 的同步写入。
- [ ] 记录现有测试结果。使用 `internal/cloud/cloudtest` 的模拟云盘扩展阻塞、失败、同名、自动改名等场景。按需用旧 CLI 在独立测试目录核对 PROPFIND、HEAD、GET，旧版 PUT 不作为备份验收依据。
- [ ] 通过现有单测锁定桌面客户端异步上传、重启恢复、大小写重命名和认证行为，后续变更不能使这些测试退化。

建议首版发布清单如下，版本号为示例。schema 仅描述登录表单，连接名称由宿主提供。缓存沿用 `vfs.DefaultTTL` 的 20 秒，暂不增加未生效的设置。

```json
{
  "id": "cmcc",
  "name": "中国移动云盘",
  "version": "0.1.0",
  "apiVersion": 1,
  "executable": "cmcc-webdav.exe",
  "icon": "icon.png",
  "protocol": "webdav",
  "schema": {
    "type": "object",
    "additionalProperties": false,
    "required": ["phone", "code"],
    "properties": {
      "phone": { "type": "string", "title": "手机号码", "pattern": "^1[0-9]{10}$" },
      "code": { "type": "string", "title": "短信验证码", "pattern": "^[0-9]{4,8}$", "writeOnly": true }
    }
  },
  "uiSchema": {
    "ui:order": ["phone", "code"],
    "code": { "ui:widget": "SmsCode", "ui:options": { "action": "send_sms", "dependsOn": "phone" } }
  }
}
```

### P1　独立进程和账号隔离

- [ ] 新增 `cmd/cmcc-webdav/main.go` 和 `internal/plugin`。入口只负责初始化脱敏日志、装配 SDK 服务端适配器并调用 `plugin.Serve`。复用 SDK 的握手和注册名，不自行监听控制端口。避免在启动时向标准输出打印欢迎信息、配置或密码。
- [ ] 实现 Info、Initialize 和 Status，校验 ProfileID 并锁定专属目录。并发调用时串行化登录、启停、注销等状态变化，不在长时间网络操作期间阻塞无关状态查询。未经初始化仅允许 Info。
- [ ] Action 分发到 `send_sms` 和 `login`，限制字段、长度和状态。将校验失败、限流、认证过期、上游异常映射到 SDK 业务错误。分别验证脱敏错误与传输断开。
- [ ] Start、Stop、Logout 分别处理监听、停止和本地凭据清理。插件端设置独立超时，Stop 或 Serve 正常返回时完成有界清理。模拟强制终止后重启，验证遗留锁、暂存和旧凭据不会串用。
- [ ] 插件专用存储复用 Store 的读取与更新逻辑，新增可选的加解密边界。Windows 用当前用户 DPAPI 绑定 profileId，先加密再原子写入，目录限制当前用户访问。禁止先落明文临时文件。原版 `config.Open` 格式不变。
- [ ] 复用 ValidPhone、ValidSMSCode、SendSMSCode 和 Login。登录及 ResolveConnection 全部成功后才发布 ready。失败或取消时清理本次草稿凭据，禁止修改已保存账号。验证码始终按字符串处理。
- [ ] 建议 accountKey 为 `SHA-256("cmcc:" + UserID)` 的小写十六进制。核验 userid / userDomainId 在重登后稳定。缺失时拒绝绑定并返回明确错误，不能用手机号、端口或 Token 顶替。过期引导重新登录，不承诺静默续期。

**完成条件**　模拟登录、错误验证码、限流、过期、重启解密、双开占用、框架正常回收和宿主异常退出均可复现。完整手机号和凭据不会出现在日志或明文文件中。

### P2　实现可确认的 WebDAV 写入

- [ ] 插件入口构造 cloud.Client、vfs.FS、davfs.FS 与 davserver.Server，保留现有 Basic 认证和 Host 限制。Start 验证登录与账号后再监听，用 Server.Addr() 组装实际 URL。独立临时目录按实例隔离，停服后关闭句柄并清理本实例暂存。
- [ ] 为插件显式启用同步 PUT 路径，默认桌面处理器保持不变。当前 `x/net/webdav v0.61.0` 的 handlePut 未处理 If-None-Match，且会把 Close 错误映射为 405。建议认证后仅对插件 PUT 使用专用处理器，其他方法继续走现有 Handler。复用 davfs 的路径校验、路径锁、完整性检查和暂存逻辑，避免复制整套 WebDAV。
- [ ] 写入顺序为解析目标、获取路径锁、检查前置条件、暂存与计算 SHA-256、校验长度及取消状态、提交云端、更新或失效目录缓存、响应、清理。零字节立即提交。限制并发临时文件数量，主动处理磁盘写满和读请求体失败。
- [ ] 普通覆盖沿用 Writer.Put 与 swapIn。仅在新文件生效后移除旧副本。重命名失败优先恢复旧文件，无法恢复时保留备份并给出可追踪的恢复提示。云端多次改名没有事务保证，不能承诺强制退出后必然恢复。
- [ ] 仅新建采用独立冲突策略。加锁后绕过陈旧目录缓存查询，已有同名即 412。验证上游是否支持拒绝同名，若仅能自动改名，按返回的文件 ID 核对最终名称，绝不进入 swapIn。只清理由本次确定新建且可识别的副本。无法证明不会覆盖时拒绝该操作并说明限制。
- [ ] 核验 `cloud.Upload` 里无 uploadId、exist、rapidUpload 和空文件分支。遇到模糊结果，用独立云端元数据核对目标名、ID、大小和可用哈希，必要时有界重查。不能依赖本机占位、VFS 缓存或同大小判断已提交。
- [ ] 区分登录过期和分片签名失效，后者沿用云客户端刷新及重试逻辑。长传输响应服从请求上下文，取消后停止新分片，已进入替换阶段只做有界收尾。连接中断由宿主标为结果未知。

**完成条件**　模拟云端阻塞时没有 2xx，触发失败时旧文件可核对，未授权覆盖时不修改原件，成功后新会话可读到目标内容。插件运行期间不创建桌面上传队列。

### P3　打包和交付

- [ ] 增加独立构建目标，插件无需前端、MyGo 运行时、托盘、挂载、SQLite 备份模块。用 `go list -deps ./cmd/cmcc-webdav` 检查实际依赖。现有桌面打包脚本和产物继续可用。
- [ ] 发布带版本的 Windows x64 压缩包，解压得到 `cmcc/` 下三件文件。另附文件 SHA-256 清单、apiVersion、SDK 版本、go-plugin 版本、构建提交号及脱敏接口样例。宿主从可信发布记录固定摘要。
- [ ] 在无旧版 data 目录、路径含中文与空格、安装目录只读的环境验收。支持 Stop 后重启、宿主崩溃后回收、插件缺失后独立修复。

## 验证清单与回滚

| 场景 | 验收证据 |
| --- | --- |
| 框架联调 | 用 SDK 的测试宿主拉起真实插件，检查 mTLS、Info、Initialize、Status、拒绝未知动作、Stop 后再次 Start、Kill 后释放两个监听端口 |
| 登录与隔离 | 假云端记录短信仅发送一次，A 账号不能用 B 的 accountKey 启动，退出登录后重启要求认证 |
| 目录和文件 | 中文、空格、#、%、多级目录、空文件、分片、秒传、Range、删除，逐项核对独立读取的内容和大小 |
| 失败注入 | 断流、短写、磁盘满、上传中取消、完成接口失败、替换中断及重启，检查 HTTP 状态、旧文件、残留副本和临时目录 |
| 同名竞争 | 两个请求同时仅新建，至多一个成功。模拟外部客户端抢先创建，保留对方文件，禁止通过自动改名覆盖 |
| 联调 | 延迟完成超过 30 秒后成功，宿主期间没有成功索引。失败后可重试。同账号重新登录换端口后原任务仍可用 |
| 桌面回归 | 原版异步 PUT、队列恢复与现有 CLI 测试通过，原配置及上传目录未被插件读取或修改 |

实施后在仓库根目录运行。独立发布构建另设 `GOWORK=off` 验证 SDK 依赖已固定并可获取。真实账号验收仅在专用测试目录内进行。真实短信发送、覆盖及删除不进入默认自动化测试。

```powershell
go test -p 1 ./...
go vet ./...
go list -deps ./cmd/cmcc-webdav
go build -trimpath -o dist/cmcc-webdav.exe ./cmd/cmcc-webdav
```

发布前记录测试版本、失败用例和上游同名行为。若发现提前成功、误覆盖或串号，停止发布插件，宿主停用受影响连接，保留云端副本及脱敏诊断。回滚时先停进程，再恢复宿主信任的上一版整包与匹配的配置备份。初版无旧包时禁用插件。原桌面版可独立使用，旧异步服务不得作为自动备份的静默替代。
