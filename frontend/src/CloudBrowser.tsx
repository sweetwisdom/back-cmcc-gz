import { useEffect, useRef, useState } from "react";
import {
  App,
  Alert,
  Breadcrumb,
  Button,
  Empty,
  Input,
  Modal,
  Space,
  Table,
  Typography,
} from "antd";
import {
  ArrowUp,
  Download,
  File,
  Folder,
  FolderPlus,
  Pencil,
  RefreshCw,
  Trash2,
  Upload,
} from "lucide-react";
import { api, date, errorText, size, upload } from "./api";
import type { CloudFile } from "./types";

interface Crumb {
  id: string;
  name: string;
}
interface Props {
  directoryOnly?: boolean;
  onDirectory?: (path: string) => void;
  account: string;
}
export default function CloudBrowser({
  directoryOnly = false,
  onDirectory,
  account,
}: Props) {
  const { message, modal } = App.useApp();
  const [stack, setStack] = useState<Crumb[]>([{ id: "/", name: "云盘" }]);
  const [items, setItems] = useState<CloudFile[]>([]),
    [loading, setLoading] = useState(false),
    [error, setError] = useState("");
  const [selected, setSelected] = useState<React.Key[]>([]);
  const [edit, setEdit] = useState<{ file?: CloudFile; name: string } | null>(
      null,
    ),
    [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState("");
  const [revision, setRevision] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const folder = stack.at(-1)!.id;
  const reload = () => setRevision((v) => v + 1);
  useEffect(() => {
    setStack([{ id: "/", name: "云盘" }]);
    setSelected([]);
  }, [account]);
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError("");
    setItems([]);
    setSelected([]);
    api<{ items: CloudFile[] }>(
      "/api/files?folder=" + encodeURIComponent(folder),
      undefined,
      controller.signal,
    )
      .then((r) => {
        if (!controller.signal.aborted) setItems(r.items);
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(errorText(e));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [folder, revision, account]);
  const path =
    "/" +
    stack
      .slice(1)
      .map((c) => c.name)
      .join("/");
  async function save() {
    if (!edit?.name.trim()) return;
    setSaving(true);
    try {
      await api("/api/files/" + (edit.file ? "rename" : "mkdir"), {
        id: edit.file?.id,
        parent: folder,
        name: edit.name.trim(),
      });
      setEdit(null);
      reload();
      message.success("已保存");
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setSaving(false);
    }
  }
  function remove() {
    modal.confirm({
      title: `删除所选 ${selected.length} 项？`,
      content: "文件将移入云盘回收站。",
      okText: "删除",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await api("/api/files/delete", { ids: selected, parent: folder });
          reload();
        } catch (e) {
          message.error(errorText(e));
          throw e;
        }
      },
    });
  }
  async function send(files: FileList | null) {
    if (!files?.length) return;
    const target = folder;
    for (const file of [...files]) {
      try {
        setUploading(file.name);
        const r = await upload(file, target, (p) =>
          setUploading(
            `${file.name} · ${p === 100 ? "正在上传到云盘…" : p + "%"}`,
          ),
        );
        message.success(file.name + (r.rapid ? "：秒传成功" : "：上传完成"));
      } catch (e) {
        message.error(file.name + "：" + errorText(e));
      }
    }
    setUploading("");
    reload();
  }
  return (
    <div className="cloud-browser">
      <div className="browser-toolbar">
        <Space wrap>
          <Button
            icon={<ArrowUp size={16} />}
            disabled={stack.length === 1}
            onClick={() => setStack((v) => v.slice(0, -1))}
          >
            上一级
          </Button>
          <Button
            icon={<RefreshCw size={16} />}
            loading={loading}
            onClick={reload}
          >
            刷新
          </Button>
          <Button
            icon={<FolderPlus size={16} />}
            onClick={() => setEdit({ name: "" })}
          >
            新建文件夹
          </Button>
          {!directoryOnly && (
            <>
              <Button
                type="primary"
                icon={<Upload size={16} />}
                disabled={!!uploading}
                onClick={() => input.current?.click()}
              >
                上传文件
              </Button>
              <Button
                danger
                icon={<Trash2 size={16} />}
                disabled={!selected.length}
                onClick={remove}
              >
                删除所选
              </Button>
            </>
          )}
        </Space>
      </div>
      <Breadcrumb
        className="cloud-crumbs"
        items={stack.map((c, i) => ({
          title: (
            <button
              className="link-button"
              onClick={() => setStack((v) => v.slice(0, i + 1))}
            >
              {i === 0 ? (
                <>
                  <Folder size={14} /> 云盘
                </>
              ) : (
                c.name
              )}
            </button>
          ),
        }))}
      />
      {error && (
        <Alert
          type="error"
          showIcon
          title="目录加载失败"
          description={error}
          action={<Button onClick={reload}>重试</Button>}
        />
      )}
      {uploading && <Alert type="info" showIcon title={uploading} />}
      <Table<CloudFile>
        rowKey="id"
        size="middle"
        loading={loading}
        dataSource={directoryOnly ? items.filter((f) => f.is_dir) : items}
        pagination={{
          pageSize: 50,
          hideOnSinglePage: true,
          showSizeChanger: false,
        }}
        scroll={{
          x: directoryOnly ? undefined : 650,
          y: directoryOnly ? 300 : undefined,
        }}
        rowSelection={
          directoryOnly
            ? undefined
            : { selectedRowKeys: selected, onChange: setSelected }
        }
        locale={{
          emptyText: (
            <Empty
              image={Empty.PRESENTED_IMAGE_SIMPLE}
              description={
                directoryOnly ? "当前目录没有子文件夹" : "当前文件夹为空"
              }
            />
          ),
        }}
        columns={[
          {
            title: "名称",
            dataIndex: "name",
            render: (_, f) => (
              <button
                className={"file-name " + (f.is_dir ? "clickable" : "")}
                onClick={() => {
                  if (f.is_dir)
                    setStack((v) => [...v, { id: f.id, name: f.name }]);
                }}
              >
                {f.is_dir ? (
                  <Folder size={20} className="folder-icon" />
                ) : (
                  <File size={20} />
                )}
                <span>{f.name}</span>
              </button>
            ),
          },
          ...(!directoryOnly
            ? [
                {
                  title: "大小",
                  width: 100,
                  render: (_: unknown, f: CloudFile) =>
                    f.is_dir ? "—" : size(f.size),
                },
                {
                  title: "修改时间",
                  width: 180,
                  render: (_: unknown, f: CloudFile) => date(f.updated),
                },
                {
                  title: "操作",
                  width: 140,
                  render: (_: unknown, f: CloudFile) => (
                    <Space>
                      <Button
                        type="text"
                        aria-label={"重命名 " + f.name}
                        icon={<Pencil size={16} />}
                        onClick={() => setEdit({ file: f, name: f.name })}
                      />
                      {!f.is_dir && (
                        <Button
                          type="text"
                          aria-label={"下载 " + f.name}
                          icon={<Download size={16} />}
                          href={
                            "/api/files/download?" +
                            new URLSearchParams({
                              id: f.id,
                              name: f.name,
                              size: String(f.size),
                            })
                          }
                          download={f.name}
                        />
                      )}
                    </Space>
                  ),
                },
              ]
            : []),
        ]}
      />
      {directoryOnly && (
        <div className="folder-confirm">
          <Typography.Text type="secondary" ellipsis title={path}>
            当前目录：{path}
          </Typography.Text>
          <Button
            type="primary"
            disabled={loading || !!error}
            onClick={() => onDirectory?.(path)}
          >
            选择当前目录
          </Button>
        </div>
      )}
      <input
        ref={input}
        type="file"
        multiple
        hidden
        onChange={(e) => {
          void send(e.target.files);
          e.target.value = "";
        }}
      />
      <Modal
        title={edit?.file ? "重命名" : "新建文件夹"}
        open={!!edit}
        onCancel={() => setEdit(null)}
        onOk={() => void save()}
        confirmLoading={saving}
        destroyOnHidden
      >
        <Input
          autoFocus
          aria-label="文件夹或文件名称"
          value={edit?.name || ""}
          onChange={(e) =>
            setEdit((v) => (v ? { ...v, name: e.target.value } : v))
          }
          onPressEnter={() => void save()}
          maxLength={255}
        />
      </Modal>
    </div>
  );
}
