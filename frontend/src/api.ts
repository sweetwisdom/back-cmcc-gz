export const displayVersion = (v: string) => (/^\d/.test(v) ? "v" + v : v);

export async function api<T = { ok: boolean }>(
  path: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const res = await fetch(path, {
    method: body === undefined ? "GET" : "POST",
    signal,
    headers:
      body === undefined
        ? {}
        : { "Content-Type": "application/json", "X-MCM": "1" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || `请求失败（${res.status}）`);
  return data as T;
}
export const errorText = (e: unknown) =>
  e instanceof Error ? e.message : String(e);
export const size = (n: number) => {
  if (!n) return "0 B";
  const i = Math.min(4, Math.floor(Math.log(n) / Math.log(1024)));
  return `${(n / 1024 ** i).toFixed(i ? 1 : 0)} ${["B", "KB", "MB", "GB", "TB"][i]}`;
};
export const date = (s: string | number) =>
  s ? new Date(s).toLocaleString("zh-CN", { hour12: false }) : "—";

export async function pickFolder(): Promise<string> {
  // 普通浏览器不加载桌面绑定，避免请求不存在的运行时。
  if ("mygo" in window) {
    const { Desktop } = await import("./mygo");
    return Desktop.pickFolder();
  }
  return (await api<{ local: string }>("/api/backups/pick", {})).local;
}

export function upload(
  file: File,
  parent: string,
  progress: (percent: number) => void,
): Promise<{ rapid: boolean }> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(
      "POST",
      "/api/files/upload?" + new URLSearchParams({ parent, name: file.name }),
    );
    xhr.setRequestHeader("X-MCM", "1");
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) progress(Math.round((e.loaded / e.total) * 100));
    };
    xhr.onload = () => {
      let data;
      try {
        data = JSON.parse(xhr.responseText);
      } catch {
        reject(new Error("上传响应无效"));
        return;
      }
      xhr.status >= 200 && xhr.status < 300
        ? resolve(data)
        : reject(new Error(data.error || "上传失败"));
    };
    xhr.onerror = () => reject(new Error("上传连接中断"));
    xhr.send(file);
  });
}
