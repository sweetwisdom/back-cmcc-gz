import { useEffect, useState } from "react";
import {
  Alert,
  App,
  Button,
  Card,
  Descriptions,
  Form,
  Input,
  Space,
  Statistic,
  Tag,
  Typography,
} from "antd";
import {
  ArrowRight,
  Cloud,
  FolderSync,
  HardDrive,
  LogOut,
  ShieldCheck,
} from "lucide-react";
import { api, displayVersion, errorText, size } from "./api";
import type { BackupTask, Status, WebClient } from "./types";
import { usePoll } from "./usePoll";

export default function Overview({
  status,
  refresh,
}: {
  status: Status;
  refresh: () => Promise<void>;
}) {
  const { message, modal } = App.useApp();
  const [form] = Form.useForm();
  const [busy, setBusy] = useState(""),
    [count, setCount] = useState(0);
  const { data: tasks } = usePoll<BackupTask[]>(
    "/api/backups",
    3000,
    status.logged_in,
    status.account,
  );
  const { data: webclient, refresh: refreshWC } = usePoll<WebClient>(
    "/api/webclient",
    30000,
  );
  useEffect(() => {
    if (count <= 0) return;
    const t = setTimeout(() => setCount((v) => v - 1), 1000);
    return () => clearTimeout(t);
  }, [count]);
  useEffect(() => {
    if (status.pending_phone && !form.getFieldValue("phone"))
      form.setFieldValue("phone", status.pending_phone);
  }, [status.pending_phone, form]);
  async function run(key: string, fn: () => Promise<unknown>, ok?: string) {
    setBusy(key);
    try {
      await fn();
      if (ok) message.success(ok);
      await refresh();
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setBusy("");
    }
  }
  const mounted = status.mounted;
  const running = status.server_running;
  const processing = status.phase === "starting" || status.phase === "stopping";
  const uploads = [...(status.uploads?.items || [])];
  return (
    <>
      <div className="page-heading">
        <div>
          <div className="eyebrow">YOUR PERSONAL CLOUD</div>
          <h1>云盘工作台</h1>
          <p>连接云端空间，安心管理每一份文件。</p>
        </div>
        <Tag
          color={
            status.logged_in && !status.token_expired ? "success" : "default"
          }
        >
          {status.logged_in
            ? status.token_expired
              ? "登录已过期"
              : "账号已连接"
            : "尚未登录"}
        </Tag>
      </div>
      <div className="overview-hero">
        <div>
          <span className="hero-label">
            <Cloud size={17} /> mCloudMount
          </span>
          <h2>
            {!status.logged_in
              ? "让文件，随时有依靠。"
              : status.token_expired
                ? "重新登录，继续保护文件。"
                : mounted
                  ? "云盘已连接到你的电脑。"
                  : running
                    ? "WebDAV 服务运行中"
                    : "一切就绪，开始连接云盘。"}
          </h2>
          <p>
            {mounted
              ? `${status.drive || "WebDAV"} 正在运行，文件可直接在资源管理器中访问。`
              : running
                ? `本机地址 ${status.webdav}，当前未挂载盘符。需要挂载时请先停止 WebDAV。`
                : "自动备份无需挂载；需要像本地磁盘一样使用时，再连接盘符。"}
          </p>
          <Space wrap>
            <Button
              type="primary"
              size="large"
              icon={<HardDrive size={17} />}
              loading={processing || busy === "mount"}
              disabled={
                (!running && (!status.logged_in || status.token_expired)) ||
                !!busy
              }
              onClick={() =>
                void run("mount", () =>
                  api(running ? "/api/unmount" : "/api/mount", {}),
                )
              }
            >
              {processing
                ? status.message
                : mounted
                  ? "卸载盘符"
                  : running
                    ? "停止 WebDAV"
                    : status.mount_supported
                      ? "挂载到 " + (status.drive || "Z:")
                      : "启动 WebDAV"}
            </Button>
            {!running && !processing && status.mount_supported && (
              <Button
                size="large"
                disabled={!status.logged_in || status.token_expired || !!busy}
                onClick={() =>
                  void run("dav", () => api("/api/mount?webdav_only=1", {}))
                }
                loading={busy === "dav"}
              >
                仅启动 WebDAV
              </Button>
            )}
            {mounted && (
              <Button
                size="large"
                onClick={() =>
                  void run("open", () => api("/api/open-drive", {}))
                }
              >
                打开盘符
              </Button>
            )}
          </Space>
        </div>
        <div className="hero-cloud">
          <Cloud size={104} strokeWidth={1} />
          <span className="hero-check">
            <ShieldCheck size={28} />
          </span>
        </div>
      </div>
      {status.error && (
        <Alert
          className="section-gap"
          type="error"
          showIcon
          title="挂载状态异常"
          description={status.error}
        />
      )}
      <div className="stats-grid">
        <Card>
          <Statistic
            title="当前账号"
            value={status.account || "未登录"}
            prefix={<Cloud size={20} />}
          />
        </Card>
        <Card>
          <Statistic
            title="自动备份任务"
            value={tasks?.length || 0}
            prefix={<FolderSync size={20} />}
          />
          <a href="#backups" className="stat-link">
            管理备份 <ArrowRight size={13} />
          </a>
        </Card>
        <Card>
          <Statistic
            title="等待备份"
            value={tasks?.reduce((n, t) => n + t.Pending, 0) || 0}
            suffix="项"
          />
        </Card>
        <Card>
          <Statistic
            title="后台上传队列"
            value={status.uploads?.pending || 0}
            suffix="项"
          />
        </Card>
      </div>
      {!status.logged_in || status.token_expired ? (
        <Card
          title={status.token_expired ? "重新登录" : "登录移动云盘"}
          className="section-gap login-card"
        >
          <Form
            form={form}
            layout="vertical"
            onFinish={(values) =>
              void run(
                "login",
                () => api("/api/login/verify", values),
                "登录成功",
              )
            }
          >
            <Form.Item
              name="phone"
              label="手机号"
              rules={[
                { required: true, message: "请输入手机号" },
                { pattern: /^1\d{10}$/, message: "请输入 11 位手机号" },
              ]}
            >
              <Input size="large" placeholder="中国大陆手机号" maxLength={11} />
            </Form.Item>
            <Form.Item label="短信验证码" required>
              <Space.Compact block>
                <Form.Item
                  name="code"
                  noStyle
                  rules={[{ required: true, message: "请输入验证码" }]}
                >
                  <Input size="large" placeholder="短信验证码" maxLength={8} />
                </Form.Item>
                <Button
                  size="large"
                  loading={busy === "sms"}
                  disabled={count > 0 || !!busy}
                  onClick={async () => {
                    try {
                      await form.validateFields(["phone"]);
                      void run(
                        "sms",
                        async () => {
                          await api("/api/login/send", {
                            phone: form.getFieldValue("phone"),
                          });
                          setCount(60);
                        },
                        "验证码已发送",
                      );
                    } catch {
                      /* 表单显示校验结果 */
                    }
                  }}
                >
                  {count ? `${count} 秒后重发` : "获取验证码"}
                </Button>
              </Space.Compact>
            </Form.Item>
            <Button
              type="primary"
              htmlType="submit"
              size="large"
              loading={busy === "login"}
              disabled={!!busy}
            >
              登录并连接账号
            </Button>
          </Form>
          <p className="muted small">
            登录信息保存在本机，备份任务按账号隔离。
          </p>
        </Card>
      ) : (
        <Card
          title="连接信息"
          className="section-gap"
          extra={
            <Button
              icon={<LogOut size={15} />}
              onClick={() =>
                modal.confirm({
                  title: "退出当前账号？",
                  content: "挂载将停止，备份任务会等待原账号重新登录。",
                  onOk: () => run("logout", () => api("/api/logout", {})),
                })
              }
            >
              退出登录
            </Button>
          }
        >
          <Descriptions
            column={2}
            items={[
              { key: "account", label: "云盘账号", children: status.account },
              {
                key: "drive",
                label: "挂载状态",
                children: mounted ? "运行中" : "未挂载",
              },
              {
                key: "webdav",
                label: "WebDAV",
                children: status.webdav ? (
                  <Typography.Text copyable>{status.webdav}</Typography.Text>
                ) : (
                  "未启动"
                ),
              },
              { key: "version", label: "应用版本", children: displayVersion(status.version) },
            ]}
          />
        </Card>
      )}
      {!!(uploads.length || status.uploads?.failed?.length) && (
        <Card title="后台上传" className="section-gap">
          {uploads.map((u) => (
            <div className="queue-row" key={u.path}>
              <span>
                {u.path}
                <small>{size(u.size)}</small>
              </span>
              <Tag
                color={
                  u.error ? "error" : u.uploading ? "processing" : "default"
                }
              >
                {u.error || (u.uploading ? "正在上传" : "等待上传")}
              </Tag>
            </div>
          ))}
          {status.uploads?.failed?.map((u, i) => (
            <Alert
              key={u.path + i}
              type="error"
              title={u.path + "：" + u.error}
              description={u.saved ? "本地副本：" + u.saved : undefined}
            />
          ))}
        </Card>
      )}
      {webclient?.supported && webclient.needs_fix && (
        <Alert
          className="section-gap"
          type="warning"
          showIcon
          title="Windows 盘符传输设置可优化"
          description="放宽单文件大小和超时限制需要管理员授权。设置完成后，已挂载盘符需重新挂载。"
          action={
            <Button
              loading={busy === "fix"}
              onClick={() =>
                void run(
                  "fix",
                  async () => {
                    await api("/api/webclient/fix", {});
                    await refreshWC();
                  },
                  "WebClient 设置已优化",
                )
              }
            >
              一键优化
            </Button>
          }
        />
      )}
    </>
  );
}
