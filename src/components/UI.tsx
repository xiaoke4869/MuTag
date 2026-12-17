import { useEffect, useRef, useState, type ComponentProps, type ReactNode } from "react";
import { LoaderCircle, RefreshCw, Search, X } from "lucide-react";
import type { Track } from "../mygo";

export function IconButton({ title, className = "", ...props }: ComponentProps<"button"> & { title: string }) {
  return <button type="button" title={title} aria-label={title} className={"icon-button " + className} {...props} />;
}

const DEFAULT_COVER = "/cover-default.svg";

export function Cover({ track, className = "" }: {
  track?: Pick<Track, "coverUrl" | "title">; className?: string;
}) {
  const [broken, setBroken] = useState("");
  const url = track?.coverUrl;
  const showDefault = !url || url === broken;
  return <span className={"cover " + className} aria-hidden="true">
    {showDefault
      ? <img src={DEFAULT_COVER} alt="" loading="lazy" />
      : <img src={url} alt="" loading="lazy" onError={() => setBroken(url)} />}
  </span>;
}

export function QueryState({ query, children }: {
  query: { isLoading: boolean; error: unknown; refetch: () => unknown }; children: ReactNode;
}) {
  if (query.isLoading) return <div className="empty-state" role="status"><LoaderCircle className="spin" />正在加载…</div>;
  if (query.error) return <div className="empty-state" role="alert">
    <strong>读取失败</strong><p>{String(query.error)}</p>
    <button type="button" className="button secondary" onClick={() => query.refetch()}><RefreshCw size={16} />重试</button>
  </div>;
  return children;
}

export function SearchBox({ value, change }: { value: string; change: (s: string) => void }) {
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k" && !document.querySelector("dialog[open]")) {
        e.preventDefault();
        input.current?.select();
      }
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, []);
  return <div className="search-box">
    <Search size={17} aria-hidden="true" />
    <input type="search" ref={input} value={value} onChange={e => change(e.target.value)}
      aria-label="搜索曲库" placeholder="搜索曲库" />
    {value ? <IconButton title="清空搜索" onClick={() => { change(""); input.current?.focus(); }}><X size={15} /></IconButton>
      : <kbd>{/Mac/.test(navigator.platform) ? "⌘ K" : "Ctrl K"}</kbd>}
  </div>;
}

export function Modal({ title, close, children, className, busy }: { className?: string; busy?: boolean; title: string; close: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const node = ref.current!;
    node.showModal();
    return () => node.close();
  }, []);
  return <dialog ref={ref} className={className} aria-label={title} onCancel={e => { e.preventDefault(); if (!busy) close(); }} onClick={e => { if (!busy && e.target === ref.current) close(); }}>
    <div className="dialog-content">
      <header className="section-head"><h2>{title}</h2><IconButton title="关闭" disabled={busy} onClick={close}><X size={18} /></IconButton></header>
      {children}
    </div>
  </dialog>;
}

export function Divider({ label, width, resize, min, max, reverse = false }: {
  label: string; width: number; resize: (width: number) => void; min: number; max: number; reverse?: boolean;
}) {
  const drag = useRef<{ x: number; width: number }>(null);
  const move = (next: number) => resize(Math.max(min, Math.min(max, next)));
  const sign = reverse ? -1 : 1;
  return <div className={"divider" + (reverse ? " reverse" : "")} role="separator" aria-orientation="vertical"
    aria-label={label} tabIndex={0} aria-valuemin={min} aria-valuemax={max} aria-valuenow={width}
    onPointerDown={e => {
      e.preventDefault();
      e.currentTarget.setPointerCapture(e.pointerId);
      drag.current = { x: e.clientX, width };
    }}
    onPointerMove={e => {
      if (drag.current) move(drag.current.width + (e.clientX - drag.current.x) * sign);
    }}
    onLostPointerCapture={() => { drag.current = null; }}
    onKeyDown={e => {
      if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
        e.preventDefault();
        move(width + (e.key === "ArrowRight" ? 8 : -8) * sign);
      }
    }} />;
}
