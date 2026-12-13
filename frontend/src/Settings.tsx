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
  Typography,
} from "antd";
import { Save } from "lucide-react";
import { api, errorText } from "./api";
import { usePoll } from "./usePoll";
import type { Settings as SettingsData, Status } from "./types";

export default function Settings({ status }: { status: Status }) {
  const { message } = App.useApp();
  const [form] = Form.useForm();
  const [saving, setSaving] = useState(false);
  const initialized = useRef(false);
  const { data, error, refresh } = usePoll<
    SettingsData & { web_access: boolean }
  >("/api/settings", 60000);
  useEffect(() => {
    if (data && !initialized.current) {
      form.setFieldsValue(data);
      initialized.current = true;
    }
  }, [data, form]);
  async function save(values: Record<string, unknown>) {
    setSaving(true);
    try {
      const body = { ...values };
      if (status.server_running) {
        delete body.drive;
        delete body.port;
      }
      await api("/api/settings", body);
      message.success("设置已保存");
      await refresh();
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setSaving(false);
    }
  }
  return (
    <>
      <div className="page-heading">
        <div>
          <div className="eyebrow">MAKE IT YOURS</div>
          <h1>设置</h1>
          <p>管理启动方式、盘符连接与本机访问。</p>
        </div>
      </div>
      {error && <Alert type="error" title={error} />}
      <Form
        form={form}
        layout="vertical"
        onFinish={(values) => void save(values)}
        className="settings-form"
      >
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
              <p>默认关闭。开启后，可用本机浏览器访问控制面板。</p>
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
        <Card title="盘符与 WebDAV" className="section-gap">
          {status.server_running && (
            <Alert
              className="section-gap"
              type="warning"
              title="请先卸载盘符，再修改盘符或端口。"
            />
          )}
          <div className="form-grid">
            <Form.Item label="挂载盘符" name="drive">
              <Select
                disabled={status.server_running}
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
                  type: "number",
                  min: 1024,
                  max: 65535,
                  message: "端口需在 1024–65535 之间",
                },
              ]}
            >
              <InputNumber
                style={{ width: "100%" }}
                disabled={status.server_running}
                min={1024}
                max={65535}
              />
            </Form.Item>
          </div>
          <Descriptions
            column={1}
            items={[
              {
                key: "user",
                label: "WebDAV 用户名",
                children: data?.webdav_user,
              },
              {
                key: "password",
                label: "WebDAV 密码",
                children: (
                  <Input.Password
                    readOnly
                    value={data?.webdav_password || ""}
                    style={{ maxWidth: 350 }}
                  />
                ),
              },
            ]}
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
              { key: "version", label: "版本", children: data?.version },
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
          disabled={!data}
        >
          保存设置
        </Button>
      </Form>
    </>
  );
}
