export function formatTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "0:00";
  const m = Math.floor(seconds / 60);
  const s = Math.floor(seconds % 60);
  return `${m}:${s.toString().padStart(2, "0")}`;
}

export function formatBytes(bytes: number): string {
  if (!bytes) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let i = 0;
  let n = bytes;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${n.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

export function formatDate(value: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString();
}

export function statusLabel(status: string): string {
  const map: Record<string, string> = {
    idle: "待扫描",
    running: "进行中",
    pending: "等待中",
    downloading: "下载中",
    done: "完成",
    failed: "失败",
    canceled: "已取消",
    paused: "暂停",
    playing: "播放中",
    stopped: "已停止",
  };
  return map[status] ?? status;
}
