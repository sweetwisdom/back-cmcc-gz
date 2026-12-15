import { useEffect, useRef, useState } from "react";
import {
  Alert,
  App,
  Button,
  Card,
  Descriptions,
  Form,
  Input,
  InputNumber,
  Select,
  Switch,
  Tag,
  Typography,
} from "antd";
import { Play, Save, Square } from "lucide-react";
import { api, displayVersion, errorText } from "./api";
import { usePoll } from "./usePoll";
import type { Settings as SettingsData, Status } from "./types";

const davFields = ["drive", "port", "webdav_user", "webdav_password"] as const;

function Address({ label, url }: { label: string; url?: string }) {
  return (
    <div className="service-address">
      <span>{label}</span>
      {url && (
        <Typography.Text
          code
          copyable={{ text: url, tooltips: ["复制" + label, "已复制"] }}
        >
          {url}
        </Typography.Text>
      )}
    </div>
  );
}

export default function Settings({
  status,
  refreshStatus,
}: {
  status: Status;
  refreshStatus: () => Promise<void>;
}) {
  const { message, modal } = App.useApp();
  const [form] = Form.useForm();
  const [saving, setSaving] = useState(false);
  const [changing, setChanging] = useState(false);
  const dirty = useRef(new Set<string>());
  const { data, error, refresh } = usePoll<SettingsData>(
    "/api/settings",
    60000,
  );
  const running = status.server_running;
  const pending =
    changing || status.phase === "starting" || status.phase === "stopping";
  const locked = running || pending || saving || !data;
  const needsLogin = !status.logged_in || status.token_expired;
  const davChanged = Form.useWatch(
    (values) => !!data && davFields.some((key) => values[key] !== data[key]),
    form,
  );
  useEffect(() => {
    if (!data) return;
    // 刷新其他窗口保存的设置时，保留本窗口未提交的修改。
    form.setFieldsValue(
      Object.fromEntries(
        Object.entries(data).filter(([key]) => !dirty.current.has(key)),
      ),
    );
  }, [data, form]);

  async function persist(values: Record<string, unknown>) {
    const changes = Object.fromEntries(
      Object.entries(values).filter(([key]) => dirty.current.has(key)),
    );
    if (!Object.keys(changes).length) return;
    await api("/api/settings", changes);
    for (const key of Object.keys(changes)) dirty.current.delete(key);
    await refresh();
  }
  async function save(values: Record<string, unknown>) {
    setSaving(true);
    try {
      await persist(values);
      message.success("设置已保存");
      await refreshStatus();
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setSaving(false);
    }
  }
  async function toggleDAV() {
    setChanging(true);
    try {
      if (!running) {
        const fields = await form.validateFields([...davFields]);
        await persist(fields);
      }
      await api(running ? "/api/unmount" : "/api/mount?webdav_only=1", {});
      await refreshStatus();
    } catch (e) {
      if (e instanceof Error) message.error(errorText(e));
    } finally {
      setChanging(false);
    }
  }
  function requestToggle() {
    if (status.mounted) {
      modal.confirm({
        title: "卸载盘符并停止 WebDAV？",
        content: "已连接的客户端将断开。自动备份会继续运行。",
        okText: "卸载并停止",
        onOk: toggleDAV,
      });
    } else void toggleDAV();
  }
  return (
    <>
      <div className="page-heading">
        <div>
          <h1>设置</h1>
          <p>管理启动方式、盘符连接与本机访问。</p>
        </div>
        <Button
          form="settings"
          type="primary"
          htmlType="submit"
          icon={<Save size={17} />}
          loading={saving}
          disabled={!data || pending}
        >
          保存设置
        </Button>
      </div>
      {error && <Alert type="error" title={error} />}
      <Form
        id="settings"
        disabled={!data || saving || changing}
        onValuesChange={(changed) =>
          Object.keys(changed).forEach((key) => dirty.current.add(key))
        }
        form={form}
        layout="vertical"
        onFinish={(values) => void save(values)}
        className="settings-form"
      >
        <Card
          title="盘符与 WebDAV"
          className="section-gap"
          extra={
            <Tag
              color={
                pending
                  ? "processing"
                  : running
                    ? "success"
                    : status.error
                      ? "error"
                      : "default"
              }
            >
              {pending
                ? "处理中"
                : status.mounted
                  ? "已挂载 " + status.drive
                  : running
                    ? "运行中"
                    : status.error
                      ? "启动异常"
                      : "未启动"}
            </Tag>
          }
        >
          <div className="dav-control">
            <Address
              label="WebDAV 地址"
              url={status.webdav || data?.webdav_url}
            />
            <Button
              htmlType="button"
              loading={pending}
              disabled={!data || saving || pending || (!running && needsLogin)}
              type={running ? "default" : "primary"}
              icon={running ? <Square size={14} /> : <Play size={15} />}
              onClick={requestToggle}
            >
              {status.mounted
                ? "卸载并停止"
                : running
                  ? "停止 WebDAV"
                  : davChanged
                    ? "保存并启动 WebDAV"
                    : "启动 WebDAV"}
            </Button>
          </div>
          <p className="dav-hint">
            {pending
              ? status.message
              : running
                ? "停止服务后可修改连接设置。修改后请在客户端更新凭据。"
                : needsLogin
                  ? "请先在概览页登录云盘。"
                  : "可单独启动供本机客户端连接，无需挂载盘符。挂载盘符时也会自动启动。"}
          </p>
          {status.error && !pending && (
            <Alert type="error" showIcon title={status.error} />
          )}
          <div className="form-grid">
            <Form.Item label="挂载盘符" name="drive">
              <Select
                disabled={locked}
                options={(data?.drives || []).map((d) => ({
                  label: d,
                  value: d,
                }))}
              />
            </Form.Item>
            <Form.Item
              label="WebDAV 端口"
              name="port"
              rules={[
                {
                  required: true,
                  type: "integer",
                  min: 1024,
                  max: 65535,
                  message: "请输入 1024–65535 之间的整数",
                },
              ]}
            >
              <InputNumber
                style={{ width: "100%" }}
                disabled={locked}
                min={1024}
                max={65535}
              />
            </Form.Item>
            <Form.Item
              label="WebDAV 用户名"
              name="webdav_user"
              rules={[
                { required: true, whitespace: true, message: "请输入用户名" },
                { pattern: /^[^:]+$/, message: "用户名不能包含冒号" },
              ]}
            >
              <Input disabled={locked} autoComplete="off" />
            </Form.Item>
            <Form.Item
              label="WebDAV 密码"
              name="webdav_password"
              rules={[
                { required: true, whitespace: true, message: "请输入密码" },
              ]}
            >
              <Input.Password readOnly={locked} autoComplete="new-password" />
            </Form.Item>
          </div>
        </Card>
        <Card title="启动与访问" className="section-gap">
          <div className="setting-row">
            <div>
              <strong>开机自启</strong>
              <p>登录 Windows 后在托盘后台运行，不弹出窗口。</p>
            </div>
            <Form.Item name="autostart" valuePropName="checked" noStyle>
              <Switch disabled={!data?.autostart_supported} />
            </Form.Item>
          </div>
          <div className="setting-row">
            <div>
              <strong>启动后自动挂载</strong>
              <p>登录有效时，自动连接到配置的盘符。</p>
            </div>
            <Form.Item name="auto_mount" valuePropName="checked" noStyle>
              <Switch />
            </Form.Item>
          </div>
          <div className="setting-row">
            <div>
              <strong>允许浏览器访问</strong>
              <Address label="浏览器地址" url={data?.panel_url} />
              <p>
                {data?.web_access
                  ? "已开启，仅限本机访问。"
                  : "当前已关闭，开启并保存后可在本机浏览器访问。"}
              </p>
            </div>
            <Form.Item name="web_access" valuePropName="checked" noStyle>
              <Switch />
            </Form.Item>
          </div>
          <Alert
            type="info"
            showIcon
            title="桌面窗口关闭后继续在托盘运行。请通过托盘菜单或侧栏退出程序。"
          />
        </Card>
        <Card title="日志与数据" className="section-gap">
          <Form.Item label="日志等级" name="log_level">
            <Select
              options={["DEBUG", "INFO", "WARNING", "ERROR"].map((v) => ({
                label: v,
                value: v,
              }))}
              style={{ width: 220 }}
            />
          </Form.Item>
          <Descriptions
            column={1}
            items={[
              {
                key: "data",
                label: "数据目录",
                children: (
                  <Typography.Text copyable>{data?.config_dir}</Typography.Text>
                ),
              },
              {
                key: "logs",
                label: "日志目录",
                children: (
                  <Typography.Text copyable>{data?.log_dir}</Typography.Text>
                ),
              },
              { key: "version", label: "版本", children: displayVersion(data?.version ?? "") },
              {
                key: "tray",
                label: "系统托盘",
                children: data?.tray_available ? "运行中" : "未运行",
              },
            ]}
          />
        </Card>
        <Button
          size="large"
          type="primary"
          htmlType="submit"
          icon={<Save size={17} />}
          loading={saving}
          disabled={!data || pending}
        >
          保存设置
        </Button>
      </Form>
    </>
  );
}
