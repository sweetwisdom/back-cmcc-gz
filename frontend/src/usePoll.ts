import { useCallback, useEffect, useRef, useState } from "react";
import { api, errorText } from "./api";

export function usePoll<T>(
  path: string,
  interval = 3000,
  enabled = true,
  scope = "",
) {
  const [data, setData] = useState<T>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const current = useRef<AbortController | null>(null);
  const refresh = useCallback(async () => {
    if (!enabled || document.hidden) return;
    current.current?.abort();
    const controller = new AbortController();
    current.current = controller;
    setLoading(true);
    try {
      const value = await api<T>(path, undefined, controller.signal);
      if (!controller.signal.aborted) {
        setData(value);
        setError("");
      }
    } catch (e) {
      if (!controller.signal.aborted) setError(errorText(e));
    } finally {
      if (current.current === controller) {
        current.current = null;
        setLoading(false);
      }
    }
  }, [path, enabled, scope]);
  useEffect(() => {
    setData(undefined);
    setError("");
    setLoading(false);
    let tick: number | undefined;
    // 隐藏时同时移除轮询定时器，恢复时立即重新读取。
    const visible = () => {
      window.clearInterval(tick);
      if (document.hidden || !enabled) {
        current.current?.abort();
        return;
      }
      void refresh();
      tick = window.setInterval(() => {
        if (!current.current) void refresh();
      }, interval);
    };
    visible();
    document.addEventListener("visibilitychange", visible);
    return () => {
      clearInterval(tick);
      current.current?.abort();
      document.removeEventListener("visibilitychange", visible);
    };
  }, [refresh, interval]);
  return { data, error, loading, refresh };
}
