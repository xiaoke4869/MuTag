import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent, type PointerEvent } from "react";
import { Check } from "lucide-react";
import { useMutation } from "@tanstack/react-query";
import { PlayerService, type Highlight } from "../lib/services";
import { formatTime } from "../lib/format";
import { HighlightStar } from "./HighlightStar";
import "./highlight-progress.css";

type Range = { start: number; end: number };
export function HighlightProgress({ trackId, duration, position, highlight, active, seek, refresh, onError }: {
  trackId: string; active: boolean; duration: number; position: number; highlight?: Highlight | null;
  seek: (value: number) => void; refresh: () => unknown; onError: (error: string) => void;
}) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState<Range | null>(null);
  const [scrub, setScrub] = useState<number | null>(null);
  const rail = useRef<HTMLDivElement>(null);
  const star = useRef<HTMLButtonElement>(null);
  const gesture = useRef<{ anchor: number; edge?: "start" | "end"; prior: Range | null } | null>(null);
  const action = useMutation({
    mutationFn: (range: Range | null) => range
      ? PlayerService.saveHighlight(trackId, range.start, range.end)
      : PlayerService.removeHighlight(trackId),
    onSuccess: () => { setEditing(false); setDraft(null); void refresh(); star.current?.focus({ preventScroll: true }); },
    onError: error => onError(String(error)),
  });
  useLayoutEffect(() => { if (editing) rail.current?.focus({ preventScroll: true }); }, [editing]);
  useEffect(() => {
    if (!editing) return;
    function cancel(event: globalThis.KeyboardEvent) {
      if (event.key === "Escape" && !action.isPending && !document.querySelector("dialog[open]")) { setEditing(false); setDraft(null); star.current?.focus(); event.stopPropagation(); }
    }
    document.addEventListener("keydown", cancel, true);
    return () => document.removeEventListener("keydown", cancel, true);
  }, [editing, action.isPending]);
  const disabled = !trackId || duration <= 0 || action.isPending;
  const minimum = Math.min(0.1, duration);
  const clamp = (value: number) => Math.min(duration, Math.max(0, value));
  const at = (event: PointerEvent) => {
    const box = rail.current!.getBoundingClientRect();
    return clamp((event.clientX - box.left) / box.width * duration);
  };
  function begin(event: PointerEvent<HTMLDivElement>) {
    if (!editing || disabled || event.button !== 0) return;
    if ((event.target as HTMLElement).closest("[data-preview]")) return;
    const value = at(event);
    const edge = (event.target as HTMLElement).dataset.edge as "start" | "end" | undefined;
    gesture.current = { anchor: value, edge, prior: draft };
    event.currentTarget.setPointerCapture(event.pointerId);
    if (!edge) setDraft(null);
    event.preventDefault();
  }
  function move(event: PointerEvent<HTMLDivElement>) {
    const drag = gesture.current;
    if (!drag) return;
    const value = at(event);
    if (drag.edge && drag.prior) {
      setDraft(drag.edge === "start"
        ? { start: Math.min(value, drag.prior.end - minimum), end: drag.prior.end }
        : { start: drag.prior.start, end: Math.max(value, drag.prior.start + minimum) });
    } else if (Math.abs(value - drag.anchor) >= minimum) {
      setDraft({ start: Math.min(value, drag.anchor), end: Math.max(value, drag.anchor) });
    }
  }
  function previewDown(event: PointerEvent<HTMLDivElement>) {
    if (!editing || disabled || event.button !== 0) return;
    event.stopPropagation();
    event.currentTarget.setPointerCapture(event.pointerId);
    setScrub(at(event));
    event.preventDefault();
  }
  function previewMove(event: PointerEvent<HTMLDivElement>) {
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    event.stopPropagation();
    setScrub(at(event));
  }
  function previewUp(event: PointerEvent<HTMLDivElement>) {
    event.stopPropagation();
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    const value = at(event);
    seek(value);
    setScrub(null);
    event.currentTarget.releasePointerCapture(event.pointerId);
  }
  function previewKey(event: KeyboardEvent<HTMLDivElement>) {
    if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    event.stopPropagation();
    const value = scrub ?? position;
    const next = event.key === "Home" ? 0 : event.key === "End" ? duration
      : clamp(value + (["ArrowLeft", "ArrowDown"].includes(event.key) ? -1 : 1) * (event.shiftKey ? 5 : 1));
    setScrub(next);
    seek(next);
  }
  function key(event: KeyboardEvent<HTMLDivElement>) {
    if (!editing || disabled) return;
    if (event.key === "Enter" && draft) { event.preventDefault(); action.mutate(draft); }
    if (event.target !== event.currentTarget || !["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const next = draft || { start: Math.min(clamp(position), Math.max(0, duration - minimum)), end: clamp(position + 10) };
    const end = event.key === "Home" ? next.start + minimum : event.key === "End" ? duration
      : clamp(next.end + (event.key === "ArrowLeft" ? -1 : 1) * (event.shiftKey ? 5 : 1));
    setDraft({ start: Math.min(next.start, duration - minimum), end: Math.max(next.start + minimum, end) });
  }
  const selected = editing ? draft : highlight;
  const style = {
    "--played": `${Math.min(100, (scrub ?? position) / (duration || 1) * 100)}%`,
    "--from": `${(selected?.start ?? 0) / (duration || 1) * 100}%`,
    "--to": `${(selected?.end ?? 0) / (duration || 1) * 100}%`,
  } as CSSProperties;
  return <div className="player-progress" data-active={active || undefined} data-editing={editing || undefined}>
    <span>{formatTime(scrub ?? position)}</span>
    <div className="highlight-timeline" style={style}>
      <div ref={rail} className="highlight-rail" data-selected={!!draft || undefined}
        role={editing ? "group" : undefined} aria-label={editing ? "选择高光片段" : undefined}
        aria-describedby={editing ? "highlight-keyboard-help" : undefined} tabIndex={editing ? 0 : undefined}
        onKeyDown={key} onPointerDown={begin} onPointerMove={move}
        onPointerUp={() => { gesture.current = null; }}
        onPointerCancel={() => { if (gesture.current) setDraft(gesture.current.prior); gesture.current = null; }}>
        <div className="highlight-line"><div className="highlight-played" />
          {selected && <div className="highlight-selection" />}
          {(editing || highlight) && <div className="highlight-particles" aria-hidden="true">{Array.from({ length: 24 }, (_, i) => <i key={i} style={{
            "--i": i, "--x": `${((i * .61803398875) % 1) * 100}%`,
            "--y": `${15 + ((i * .41421356237) % 1) * 70}%`, "--size": `${.7 + (i % 4) * .25}px`,
          } as CSSProperties} />)}</div>}
        </div>
        {editing && <div className="highlight-preview" data-preview role="slider" tabIndex={disabled ? -1 : 0}
          aria-label="试听位置" aria-orientation="horizontal" aria-valuemin={0} aria-valuemax={duration} aria-valuenow={scrub ?? position}
          aria-valuetext={formatTime(scrub ?? position)} title={`试听 ${formatTime(scrub ?? position)}`}
          style={{ left: `var(--played)` }} onPointerDown={previewDown} onPointerMove={previewMove}
          onPointerUp={previewUp} onPointerCancel={() => setScrub(null)} onKeyDown={previewKey} />}
        {!editing && <input className="highlight-seek" type="range" aria-label="播放进度" min={0} max={duration || 1} step={0.1}
          disabled={disabled} value={scrub ?? Math.min(position, duration)} onChange={e => setScrub(Number(e.target.value))}
          onPointerUp={e => { seek(Number(e.currentTarget.value)); setScrub(null); }}
          onPointerCancel={() => setScrub(null)} onKeyUp={e => { if (["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown"].includes(e.key)) { seek(Number(e.currentTarget.value)); setScrub(null); } }} />}
        {editing && draft && (["start", "end"] as const).map(edge => <div key={edge} className="highlight-handle" data-edge={edge}
          role="slider" tabIndex={action.isPending ? -1 : 0} aria-label={edge === "start" ? "高光开始时间" : "高光结束时间"}
          aria-valuetext={formatTime(draft[edge])} aria-valuenow={draft[edge]} aria-orientation="horizontal"
          aria-valuemin={edge === "start" ? 0 : draft.start + minimum}
          aria-valuemax={edge === "start" ? draft.end - minimum : duration}
          style={{ left: `var(--${edge === "start" ? "from" : "to"})` }} onKeyDown={event => {
            if (action.isPending || !["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)) return;
            event.preventDefault(); event.stopPropagation();
            const min = edge === "start" ? 0 : draft.start + minimum;
            const max = edge === "start" ? draft.end - minimum : duration;
            const next = event.key === "Home" ? min : event.key === "End" ? max
              : draft[edge] + (["ArrowLeft", "ArrowDown"].includes(event.key) ? -1 : 1) * (event.shiftKey ? 5 : .1);
            setDraft({ ...draft, [edge]: Math.max(min, Math.min(max, next)) });
          }} />)}
      </div>
      {editing && draft && <div className="highlight-confirm" style={{ left: "clamp(22px, var(--to), calc(100% - 22px))" }}>
        <span>{formatTime(draft.start)}–{formatTime(draft.end)}</span>
        <button type="button" aria-label="确认高光片段" title="确认高光片段" disabled={action.isPending} onClick={() => action.mutate(draft)}><Check size={14} /></button>
      </div>}
    </div>
    <span>{trackId ? formatTime(duration) : ""}</span>
    <button ref={star} type="button" className="highlight-star" aria-pressed={!!highlight} aria-expanded={editing}
      title={highlight ? `取消高光片段 ${formatTime(highlight.start)}–${formatTime(highlight.end)}` : editing ? "取消选择高光片段" : "选择高光片段"}
      aria-label={highlight ? "取消高光片段" : editing ? "取消选择高光片段" : "选择高光片段"} disabled={disabled || (!highlight && !active)}
      data-editing={editing || undefined} onClick={() => {
        if (highlight) action.mutate(null);
        else { setDraft(null); setEditing(!editing); }
      }}><HighlightStar saved={!!highlight} /></button>
    {editing && <span className="sr-only" id="highlight-keyboard-help">拖动选择片段，或用方向键选择、Tab 调整开始与结束时间，Enter 确认，Escape 取消。</span>}
  </div>;
}
