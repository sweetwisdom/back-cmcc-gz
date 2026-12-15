import { useEffect, useState } from "react";
import {
  Alert,
  App as AntApp,
  Badge,
  Button,
  Empty,
  Input,
  Layout,
  Menu,
  Space,
  Spin,
  Tag,
} from "antd";
import {
  Cloud,
  Files,
  FolderSync,
  LayoutDashboard,
  Power,
  RefreshCw,
  ScrollText,
  Settings as SettingsIcon,
} from "lucide-react";
import { api, displayVersion, errorText } from "./api";
import { usePoll } from "./usePoll";
import Overview from "./Overview";
import Backups from "./Backups";
import CloudBrowser from "./CloudBrowser";
import Settings from "./Settings";
import type { Status } from "./types";

const views = [
  { key: "overview", label: "概览", icon: <LayoutDashboard size={19} /> },
  { key: "backups", label: "自动备份", icon: <FolderSync size={19} /> },
  { key: "files", label: "云盘文件", icon: <Files size={19} /> },
  { key: "settings", label: "设置", icon: <SettingsIcon size={19} /> },
  { key: "logs", label: "运行日志", icon: <ScrollText size={19} /> },
];
function currentView() {
  const hash = location.hash.slice(1);
  return views.some((v) => v.key === hash) ? hash : "overview";
}
function Logs() {
  const { data, error, loading, refresh } = usePoll<{ lines: string[] }>(
    "/api/logs",
    2000,
  );
  const [search, setSearch] = useState("");
  return (
    <>
      <div className="page-heading">
        <div>
          <div className="eyebrow">ACTIVITY & DIAGNOSTICS</div>
          <h1>运行日志</h1>
          <p>查看连接、备份和文件传输的最近运行记录。</p>
        </div>
        <Button
          icon={<RefreshCw size={16} />}
          loading={loading}
          onClick={() => void refresh()}
        >
          刷新
        </Button>
      </div>
      {error && <Alert type="error" title={error} />}
      <div className="surface log-surface">
        <Input.Search
          placeholder="筛选日志内容"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          allowClear
        />
        <pre className="log-content">
          {data?.lines
            .filter((l) => l.toLowerCase().includes(search.toLowerCase()))
            .join("\n") || "暂无日志"}
        </pre>
      </div>
    </>
  );
}

export default function App() {
  const { message, modal } = AntApp.useApp();
  const [view, setView] = useState(currentView),
    [exited, setExited] = useState(false);
  const {
    data: status,
    error,
    refresh,
  } = usePoll<Status>("/api/status", 3000, !exited);
  useEffect(() => {
    const route = () => setView(currentView());
    window.addEventListener("hashchange", route);
    return () => window.removeEventListener("hashchange", route);
  }, []);
  useEffect(() => {
    if (!window.mygo) return;
    const off = window.mygo.on("downloadDone", (value: unknown) => {
      const d = value as { path: string; error: string };
      d.error
        ? message.error("下载失败：" + d.error)
        : message.success("已下载到 " + d.path);
    });
    return off;
  }, [message]);
  function quit() {
    modal.confirm({
      title: "退出 mCloudMount？",
      content:
        "退出后盘符会卸载，备份和上传停止；未完成任务将在下次启动时继续。",
      okText: "退出程序",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await api("/api/quit", {});
          setExited(true);
        } catch (e) {
          message.error(errorText(e));
          throw e;
        }
      },
    });
  }
  if (exited)
    return (
      <div className="boot-state">
        <Cloud size={48} />
        <h2>mCloudMount 已退出</h2>
        <p>可关闭此窗口。</p>
      </div>
    );
  return (
    <Layout className="app-layout">
      <Layout.Sider width={218} theme="light" className="sidebar">
        <div className="brand">
          <span className="brand-icon">
            <Cloud size={24} />
          </span>
          <div>
            <strong>mCloudMount</strong>
            <small>个人云盘工作台</small>
          </div>
        </div>
        <div className="nav-label">工作空间</div>
        <Menu
          mode="inline"
          selectedKeys={[view]}
          items={views}
          onClick={({ key }) => {
            location.hash = key;
          }}
        />
        <div className="sidebar-footer">
          <div className="local-status">
            <Badge status={error ? "error" : "success"} />
            {error ? "连接中断" : "本机服务运行中"}
          </div>
          <Button type="text" icon={<Power size={16} />} onClick={quit}>
            退出程序
          </Button>
          <span className="version">
            {status?.version ? "mCloudMount " + displayVersion(status.version) : "mCloudMount"}
          </span>
        </div>
      </Layout.Sider>
      <Layout className="main-layout">
        <header className="workspace-bar">
          <Space>
            <span className="workspace-dot" /> 个人工作空间
          </Space>
          <Space>
            <Tag bordered={false}>{window.mygo ? "桌面版" : "浏览器面板"}</Tag>
            <span className="account-label">{status?.account || "未登录"}</span>
          </Space>
        </header>
        <Layout.Content className="workspace-content">
          {error && (
            <Alert
              className="section-gap"
              type="error"
              showIcon
              title="无法连接本机服务"
              description={error}
              action={<Button onClick={() => void refresh()}>重试</Button>}
            />
          )}
          {!status ? (
            <div className="boot-state">
              <Spin size="large" />
              <p>正在连接本机服务…</p>
            </div>
          ) : (
            <>
              {view === "overview" && (
                <Overview status={status} refresh={refresh} />
              )}
              {view === "backups" && (
                <Backups key={status.account} status={status} />
              )}
              {view === "files" && (
                <>
                  <div className="page-heading">
                    <div>
                      <div className="eyebrow">ALL YOUR FILES</div>
                      <h1>云盘文件</h1>
                      <p>浏览、整理和传输你的云端文件。</p>
                    </div>
                  </div>
                  <div className="surface">
                    {status.logged_in && !status.token_expired ? (
                      <CloudBrowser account={status.account} />
                    ) : (
                      <Empty description="请先到概览页登录云盘" />
                    )}
                  </div>
                </>
              )}
              {view === "settings" && (
                <Settings status={status} refreshStatus={refresh} />
              )}
              {view === "logs" && <Logs />}
            </>
          )}
        </Layout.Content>
      </Layout>
    </Layout>
  );
}
