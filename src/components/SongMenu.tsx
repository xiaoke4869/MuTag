import { useLayoutEffect, useRef } from "react";
import { FilePenLine, FileText, ListX, Pause, Play, Tags, WandSparkles } from "lucide-react";
import type { Track } from "../lib/services";
import { playable } from "../lib/library";

export type MenuPosition = { x: number; y: number; track?: Track; button: HTMLElement };

export function SongMenu({ position, count, close, action, playing, play, clear, remove, removeCount, fileInfo }: {
  position: MenuPosition; count: number; close: () => void;
  clear?: () => void;
  remove?: () => void;
  removeCount?: number;
  fileInfo: (track: Track, position: { x: number; y: number }) => void;
  action: (kind: "edit" | "batch" | "rename") => void; playing: boolean; play: (t: Track) => void;
}) {
  const menu = useRef<HTMLDivElement>(null);
  const { x, y, track, button } = position;
  useLayoutEffect(() => {
    const el = menu.current!;
    el.style.left = Math.max(6, Math.min(x, innerWidth - el.offsetWidth - 6)) + "px";
    el.style.top = Math.max(6, Math.min(y, innerHeight - el.offsetHeight - 6)) + "px";
    el.querySelector("button")?.focus({ preventScroll: true });
    const outside = (event: Event) => { if (!el.contains(event.target as Node)) close(); };
    document.addEventListener("pointerdown", outside, true);
    window.addEventListener("resize", close);
    window.addEventListener("blur", close);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      window.removeEventListener("resize", close);
      window.removeEventListener("blur", close);
    };
  }, [position]);
  function dismiss() {
    close();
    button.focus({ preventScroll: true });
  }
  return <div ref={menu} role="menu" aria-label="歌曲操作" className="song-menu"
    onKeyDown={e => {
      if (e.key === "Escape" || e.key === "Tab") { dismiss(); return; }
      if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
      e.preventDefault();
      const items = [...e.currentTarget.querySelectorAll<HTMLButtonElement>("button:enabled")];
      const i = items.indexOf(document.activeElement as HTMLButtonElement);
      items[(i + (e.key === "ArrowUp" ? -1 : 1) + items.length) % items.length]?.focus();
    }}>
    <button role="menuitem" onClick={() => { dismiss(); action("edit"); }}><Tags />编辑标签</button>
    <button role="menuitem" onClick={() => { dismiss(); action("batch"); }}><WandSparkles />自动匹配标签<small>{count} 首</small></button>
    <button role="menuitem" onClick={() => { dismiss(); action("rename"); }}><FilePenLine />重命名文件<small>{count} 首</small></button>
    {track && <button role="menuitem" className="menu-separated"
      onClick={() => { dismiss(); fileInfo(track, { x, y }); }}><FileText />文件信息</button>}
    {track && <button role="menuitem" className="menu-separated" disabled={!playable(track)}
      onClick={() => { dismiss(); play(track); }}>{playing ? <Pause /> : <Play />}{playing ? "暂停" : "播放"}</button>}
    {remove && <button role="menuitem" className="menu-separated error"
      onClick={() => { dismiss(); remove(); }}><ListX />从列表移除<small>{removeCount ?? count} 首</small></button>}
    {!track && clear && <button role="menuitem" className="menu-separated error"
      onClick={() => { dismiss(); clear(); }}><ListX />清空全部歌曲</button>}
  </div>;
}
