import { useState } from "react";
import {
  Alert,
  App,
  Button,
  Drawer,
  Empty,
  Form,
  Input,
  Modal,
  Progress,
  Space,
  Switch,
  Table,
  Tag,
  Typography,
} from "antd";
import { FolderOpen, FolderSearch, Plus, RefreshCw } from "lucide-react";
import { api, date, errorText, pickFolder, size } from "./api";
import { usePoll } from "./usePoll";
import CloudBrowser from "./CloudBrowser";
import type { BackupTask, Status } from "./types";

export default function Backups({ status }: { status: Status }) {
  const { message, modal } = App.useApp();
  const {
    data: tasks,
    error,
    loading,
    refresh,
  } = usePoll<BackupTask[]>(
    "/api/backups",
    3000,
    status.logged_in,
    status.account,
  );
  const [editing, setEditing] = useState<Partial<BackupTask> | null>(null),
    [browse, setBrowse] = useState(false),
    [picking, setPicking] = useState(false),
    [saving, setSaving] = useState(false);
  const [busy, setBusy] = useState<Record<string, boolean>>({});
  const [form] = Form.useForm();
  const usable = status.logged_in && !status.token_expired;
  function edit(task: Partial<BackupTask> = {}) {
    form.resetFields();
    form.setFieldsValue({ ...task, Enabled: task.Enabled ?? !task.Paused });
    setEditing(task);
  }
  async function choose() {
    setPicking(true);
    try {
      const path = await pickFolder();
      if (path) {
        form.setFieldValue("Local", path);
        if (!form.getFieldValue("Name"))
          form.setFieldValue(
            "Name",
            path
              .replace(/[\\/]+$/, "")
              .split(/[\\/]/)
              .pop(),
          );
        if (!form.getFieldValue("Remote"))
          form.setFieldValue(
            "Remote",
            "/电脑备份/" +
              path
                .replace(/[\\/]+$/, "")
                .split(/[\\/]/)
                .pop(),
          );
      }
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setPicking(false);
    }
  }
  async function save() {
    try {
      const values = await form.validateFields();
      setSaving(true);
      await api("/api/backups/save", { ...values, ID: editing?.ID || 0 });
      setEditing(null);
      message.success("备份任务已保存");
      void refresh();
    } catch (e) {
      if (e instanceof Error) message.error(e.message);
    } finally {
      setSaving(false);
    }
  }
  async function action(t: BackupTask, a: string) {
    const key = t.ID + ":" + a;
    setBusy((v) => ({ ...v, [key]: true }));
    try {
      await api("/api/backups/" + a, { ID: t.ID });
      void refresh();
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setBusy((v) => ({ ...v, [key]: false }));
    }
  }
  return (
    <>
      <div className="page-heading">
        <div>
          <div className="eyebrow">PROTECT YOUR FILES</div>
          <h1>自动备份</h1>
          <p>本地文件夹的每一次变化，都有一份云端留存。</p>
        </div>
        <Button
          type="primary"
          icon={<Plus size={17} />}
          disabled={!usable}
          onClick={() => edit()}
        >
          新建任务
        </Button>
      </div>
      <Alert
        className="section-gap"
        type="info"
        showIcon
        title="单向备份，保留云端历史路径"
        description="新增或修改会自动上传。本地删除、移动或重命名不会删除云盘中的原文件；同路径内容不同时以本地版本为准。"
      />
      {error && (
        <Alert
          type="error"
          title={error}
          action={<Button onClick={() => void refresh()}>重试</Button>}
        />
      )}
      <div className="surface">
        <Table<BackupTask>
          rowKey="ID"
          loading={loading && !tasks}
          dataSource={tasks || []}
          pagination={false}
          scroll={{ x: 1000 }}
          locale={{
            emptyText: (
              <Empty
                description={
                  usable
                    ? "还没有备份任务，添加一个文件夹开始保护文件"
                    : "请先到概览页登录云盘"
                }
              />
            ),
          }}
          columns={[
            {
              title: "任务名称 / 备份目录",
              width: 320,
              render: (_, t) => (
                <div className="task-paths">
                  <strong>
                    <FolderOpen size={17} />
                    <span title={t.Name}>{t.Name}</span>
                  </strong>
                  <div className="small muted task-remote" title={t.Remote}>
                    云盘：{t.Remote}
                  </div>
                  <Typography.Text
                    type="secondary"
                    copyable
                    ellipsis={{ tooltip: t.Local }}
                    style={{ maxWidth: 280 }}
                  >
                    {t.Local}
                  </Typography.Text>
                </div>
              ),
            },
            {
              title: "启用",
              width: 80,
              render: (_, t) => (
                <Switch
                  aria-label={"启用任务 " + t.Name}
                  checked={!t.Paused}
                  checkedChildren="开"
                  unCheckedChildren="关"
                  loading={busy[t.ID + ":pause"] || busy[t.ID + ":resume"]}
                  onChange={(enabled) =>
                    void action(t, enabled ? "resume" : "pause")
                  }
                />
              ),
            },
            {
              title: "状态",
              width: 180,
              render: (_, t) => (
                <>
                  <Tag
                    color={
                      t.Error
                        ? "error"
                        : t.Paused
                          ? "default"
                          : t.Active
                            ? "processing"
                            : "success"
                    }
                  >
                    {t.Paused ? "已关闭" : t.State || "等待扫描"}
                  </Tag>
                  <div className="small muted">
                    待处理 {t.Pending} · 失败 {t.Failed}
                  </div>
                  {t.Active > 0 && (
                    <>
                      <Progress
                        percent={
                          t.Total
                            ? Math.min(
                                100,
                                Math.round((t.Done / t.Total) * 100),
                              )
                            : 0
                        }
                        size="small"
                      />
                      <div className="small">
                        {size(t.Done)} / {size(t.Total)}
                      </div>
                    </>
                  )}
                  {t.Error && <div className="small error-text">{t.Error}</div>}
                </>
              ),
            },
            { title: "最近备份", width: 150, render: (_, t) => date(t.Last) },
            {
              title: "操作",
              width: 200,
              fixed: "right",
              render: (_, t) => (
                <Space size={4} wrap>
                  <Button size="small" onClick={() => edit(t)}>
                    编辑
                  </Button>
                  <Button
                    size="small"
                    disabled={t.Paused}
                    loading={busy[t.ID + ":scan"]}
                    icon={<RefreshCw size={13} />}
                    onClick={() => void action(t, "scan")}
                  >
                    扫描
                  </Button>
                  {t.Failed > 0 && (
                    <Button
                      size="small"
                      loading={busy[t.ID + ":retry"]}
                      onClick={() => void action(t, "retry")}
                    >
                      重试
                    </Button>
                  )}
                  <Button
                    size="small"
                    danger
                    onClick={() =>
                      modal.confirm({
                        title: "删除这个备份任务？",
                        content: "只移除任务及索引，本地和云盘文件都会保留。",
                        okText: "删除任务",
                        okButtonProps: { danger: true },
                        onOk: () => action(t, "delete"),
                      })
                    }
                  >
                    删除
                  </Button>
                </Space>
              ),
            },
          ]}
        />
      </div>
      <Drawer
        title={editing?.ID ? "编辑备份任务" : "新建备份任务"}
        open={!!editing}
        width={600}
        onClose={() => {
          setEditing(null);
          setBrowse(false);
        }}
        extra={
          <Button
            type="primary"
            loading={saving}
            disabled={!usable || picking}
            onClick={() => void save()}
          >
            保存任务
          </Button>
        }
        destroyOnHidden
      >
        <Form form={form} layout="vertical">
          <Form.Item
            label="任务名称"
            name="Name"
            rules={[
              { required: true, whitespace: true, message: "请输入任务名称" },
              { max: 80, message: "任务名称最多 80 字" },
            ]}
          >
            <Input placeholder="例如：工作资料备份" maxLength={80} />
          </Form.Item>
          <Form.Item
            label="启用任务"
            name="Enabled"
            valuePropName="checked"
            extra="关闭后暂停扫描和上传，保留任务及已有文件；重新启用后补传。"
          >
            <Switch checkedChildren="开" unCheckedChildren="关" />
          </Form.Item>
          <Form.Item label="本地文件夹" required>
            <Space.Compact block>
              <Form.Item
                name="Local"
                noStyle
                rules={[{ required: true, message: "请选择或输入本地文件夹" }]}
              >
                <Input placeholder="D:\工作资料" />
              </Form.Item>
              <Button
                loading={picking}
                icon={<FolderOpen size={16} />}
                onClick={() => void choose()}
              >
                选择文件夹
              </Button>
            </Space.Compact>
          </Form.Item>
          <Form.Item label="云盘目标目录" required>
            <Space.Compact block>
              <Form.Item
                name="Remote"
                noStyle
                rules={[
                  { required: true, message: "请选择或输入云盘目录" },
                  { pattern: /^\//, message: "云盘路径需以 / 开头" },
                ]}
              >
                <Input placeholder="/电脑备份/工作资料" />
              </Form.Item>
              <Button
                icon={<FolderSearch size={16} />}
                onClick={() => setBrowse(true)}
              >
                浏览云盘
              </Button>
            </Space.Compact>
          </Form.Item>
          <Form.Item
            label="排除规则"
            name="Exclude"
            extra="每行一个文件名或相对路径，支持 * 和 ?。Office 临时文件等会自动跳过。"
          >
            <Input.TextArea rows={5} placeholder={"*.log\n缓存\n输出/*.zip"} />
          </Form.Item>
        </Form>
        <Alert
          type="warning"
          showIcon
          title="同路径内容不同时，本地版本将替换云端版本。"
          description="建议为每个任务选择独立、互不嵌套的目标目录。云盘目标目录不存在时会自动创建。"
        />
      </Drawer>
      <Modal
        title="选择云盘备份目录"
        open={browse && !!editing}
        width={760}
        onCancel={() => setBrowse(false)}
        footer={null}
        destroyOnHidden
      >
        <CloudBrowser
          directoryOnly
          account={status.account}
          onDirectory={(path) => {
            form.setFieldValue("Remote", path);
            setBrowse(false);
          }}
        />
      </Modal>
    </>
  );
}
