import { useLayoutEffect, useRef, useState } from "react";
import { Check, Copy, X } from "lucide-react";
import type { Track } from "../lib/services";
import { fileName } from "../lib/track-utils";
import { formatBytes, formatTime } from "../lib/format";
import { IconButton } from "./UI";

export function TrackInfoPopover({ track, position, close }: {
  track: Track; position: { x: number; y: number }; close: () => void;
}) {
  const panel = useRef<HTMLElement>(null);
  const [copyState, setCopyState] = useState<"idle" | "copied" | "failed">("idle");
  const facts = [
    ["标题", track.title], ["艺术家", track.artist], ["专辑", track.album],
    ["文件名", fileName(track.path)], ["格式", track.format], ["大小", formatBytes(track.size)],
    ["时长", formatTime(track.duration)], ["采样率", track.sampleRate ? track.sampleRate + " Hz" : ""],
    ["比特率", track.bitrate ? track.bitrate + " kbps" : ""], ["路径", track.path],
  ].map(([label, value]) => [label, value || "未知"] as const);
  const text = facts.map(([label, value]) => `${label}: ${value}`).join("\n");

  useLayoutEffect(() => {
    const el = panel.current!;
    el.style.left = Math.max(8, Math.min(position.x, innerWidth - el.offsetWidth - 8)) + "px";
    el.style.top = Math.max(8, Math.min(position.y, innerHeight - el.offsetHeight - 8)) + "px";
    const outside = (event: PointerEvent) => { if (!el.contains(event.target as Node)) close(); };
    const key = (event: KeyboardEvent) => { if (event.key === "Escape") close(); };
    document.addEventListener("pointerdown", outside, true);
    window.addEventListener("keydown", key);
    window.addEventListener("resize", close);
    window.addEventListener("blur", close);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      window.removeEventListener("keydown", key);
      window.removeEventListener("resize", close);
      window.removeEventListener("blur", close);
    };
  }, [position, close]);

  async function copy() {
    try {
      let copied = false;
      if (navigator.clipboard?.writeText) {
        try { await navigator.clipboard.writeText(text); copied = true; } catch { /* Use the WebView fallback. */ }
      }
      if (!copied) {
        const field = document.createElement("textarea");
        field.value = text;
        field.style.position = "fixed";
        field.style.opacity = "0";
        document.body.append(field);
        field.select();
        try { copied = document.execCommand("copy"); } finally { field.remove(); }
      }
      if (!copied) throw new Error("Clipboard unavailable");
      setCopyState("copied");
      window.setTimeout(() => setCopyState("idle"), 1800);
    } catch {
      setCopyState("failed");
    }
  }

  return <section ref={panel} className="track-info-popover" role="dialog" aria-label="文件信息">
    <header className="track-info-head">
      <div><strong>{track.title || "未命名歌曲"}</strong><small>{track.artist || "未知艺术家"}</small></div>
      <IconButton title="关闭文件信息" onClick={close}><X size={16} /></IconButton>
    </header>
    <dl className="track-info-facts">
      {facts.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
    </dl>
    <footer className="track-info-actions">
      <span aria-live="polite">{copyState === "copied" ? "已复制歌曲信息" : copyState === "failed" ? "复制失败，可选择文字复制" : ""}</span>
      <button className="button secondary" onClick={copy}>
        {copyState === "copied" ? <Check size={15} /> : <Copy size={15} />}
        {copyState === "copied" ? "已复制" : "复制歌曲信息"}
      </button>
    </footer>
  </section>;
}
