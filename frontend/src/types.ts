export interface UploadItem {
  path: string;
  size: number;
  uploading: boolean;
  attempts: number;
  error: string;
  saved?: string;
}
export interface Status {
  logged_in: boolean;
  account: string;
  token_expired: boolean;
  drive: string;
  mounted: boolean;
  server_running: boolean;
  webdav: string;
  phase: string;
  message: string;
  error: string;
  pending_phone: string;
  mount_supported: boolean;
  version: string;
  uploads?: { items: UploadItem[]; failed: UploadItem[]; pending: number };
}
export interface BackupTask {
  ID: number;
  Name: string;
  Enabled?: boolean;
  Local: string;
  Remote: string;
  Exclude: string;
  Paused: boolean;
  Pending: number;
  Failed: number;
  Error: string;
  State: string;
  Last: number;
  Done: number;
  Total: number;
  Active: number;
}
export interface CloudFile {
  id: string;
  name: string;
  is_dir: boolean;
  size: number;
  updated: string | number;
}
export interface Settings {
  panel_url: string;
  web_access: boolean;
  webdav_url: string;
  autostart: boolean;
  autostart_supported: boolean;
  auto_mount: boolean;
  tray_available: boolean;
  mount_supported: boolean;
  drive: string;
  drives: string[];
  port: number;
  webdav_user: string;
  webdav_password: string;
  log_level: string;
  log_dir: string;
  config_dir: string;
  version: string;
}
export interface WebClient {
  supported: boolean;
  needs_fix: boolean;
  running: boolean;
  file_size_limit: number;
  timeout: number;
  auto_start: boolean;
}
