import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import { ArrowDown, ArrowUp, Ellipsis, Pause, PencilLine, Play } from "lucide-react";
import { Cover, Divider, IconButton } from "./UI";
import { usePreference } from "../lib/desktop";
import { formatTime } from "../lib/format";
import { playable, useTrackCover } from "../lib/library";
import type { Track } from "../lib/services";
import type { SortKey } from "../lib/track-utils";
import { useSongMarquee, type SelectRange } from "./useSongMarquee";

const labels = { title: "标题", artist: "艺术家", album: "专辑", year: "年份", format: "格式", duration: "时长" };
type Column = keyof typeof labels;
const columns = Object.keys(labels) as Column[];
const minimum = { title: 120, artist: 95, album: 95, year: 57, format: 55, duration: 50 };
type Props = {
  rows: Track[]; selected: Set<string>; drafts: Set<string>; checks: boolean; playing?: string; pending: boolean;
  sort: SortKey; descending: boolean; toggleSort: (key: SortKey) => void;
  select: (track: Track, toggle?: boolean, range?: boolean) => void;
  selectRange: SelectRange;
  selectAll: (checked: boolean) => void; play: (t: Track) => void;
  menu: (e: React.MouseEvent, t: Track) => void; dismiss: () => void;
  cursor: string; step: (delta: number, range: boolean) => void;
};

// Only mounted virtual rows hold full-size embedded artwork.
function SongCover({ track }: { track: Track }) {
  const coverUrl = useTrackCover(track.status === "missing" ? "" : track.id, track.coverUrl);
  return <Cover track={{ title: track.title, coverUrl }} />;
}

export function SongTable({ rows, selected, drafts, checks, playing, pending, sort, descending,
  toggleSort, select, selectRange, selectAll, play, menu, dismiss, cursor, step }: Props) {
  const root = useRef<HTMLDivElement>(null);
  const scroll = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(768);
  const [order, setOrder] = usePreference("column-order", columns);
  const [hidden, setHidden] = usePreference<Column[]>("hidden-columns", []);
  const [sizes, resize] = usePreference<Partial<Record<Column, number>>>("column-widths", {});
  const [popup, setPopup] = useState<{ x: number; y: number }>();
  const [dragged, drag] = useState<Column>();
  const mobile = width < 510;
  const rowHeight = mobile ? 60 : 53;
  const marquee = useSongMarquee(rows, rowHeight, selected, checks, selectRange);
  const columnsShown = order.filter(k => k === "title" || (!hidden.includes(k) &&
    width >= ({ year: 705, album: 585, artist: 510, duration: 365, format: 510 })[k] + (checks ? 30 : 0)));
  const count = useMemo(() => checks ? rows.reduce((n, t) => n + Number(selected.has(t.id)), 0) : 0, [checks, rows, selected]);
  const template = [checks ? "30px" : "", "36px", ...columnsShown.map(k => {
    if (!mobile && sizes[k]) return sizes[k] + "px";
    if (k === "title") return "minmax(" + (mobile ? 85 : 132) + "px,1.35fr)";
    return k === "album" || k === "artist" ? "minmax(95px,1fr)" : minimum[k] + 5 + "px";
  }), mobile ? "42px" : "34px"].join(" ");
  const virtual = useVirtualizer({
    count: rows.length, getScrollElement: () => scroll.current, estimateSize: () => rowHeight,
    overscan: 6, getItemKey: index => rows[index]!.id, scrollPaddingStart: 34, scrollMargin: 34,
  });
  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => { if (entry) setWidth(entry.contentRect.width); });
    observer.observe(root.current!);
    return () => observer.disconnect();
  }, []);
  useEffect(() => { virtual.measure(); }, [mobile, virtual]);
  useEffect(() => { scroll.current?.scrollTo({ top: 0 }); }, [rows]);
  useEffect(() => {
    if (marquee.cancel.current) return;
    const index = rows.findIndex(t => t.id === cursor);
    if (index >= 0) virtual.scrollToIndex(index, { align: "auto" });
  }, [cursor, rows, virtual]);
  useEffect(() => {
    if (!popup) return;
    const close = (e: PointerEvent) => { if (!(e.target as Element).closest(".columns-menu")) setPopup(undefined); };
    document.addEventListener("pointerdown", close);
    return () => document.removeEventListener("pointerdown", close);
  }, [popup]);
  const minWidth = columnsShown.reduce((n,k) => n + (mobile ? (k === "title" ? 85 : minimum[k]) : sizes[k] || minimum[k]), (checks ? 30 : 0) + 96);
  return <div className="table-wrap" ref={root}>
    <div className="track-scroll" tabIndex={0} ref={scroll} onScroll={() => { dismiss(); setPopup(undefined); }}
      onMouseDown={marquee.onMouseDown} onClickCapture={marquee.preventDragClick} onDoubleClickCapture={marquee.preventDragClick}
      aria-label="歌曲列表" role="list" onKeyDown={e => {
        if (e.key === "Escape") { marquee.cancel.current?.(); setPopup(undefined); selectAll(false); }
        if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
        e.preventDefault(); scroll.current?.focus({ preventScroll: true });
        step(e.key === "ArrowUp" ? -1 : 1, e.shiftKey);
      }}>
      <div style={{ minWidth, "--cols": template } as CSSProperties}>
        <div className="table-head song-grid" onContextMenu={e => {
          e.preventDefault();
          setPopup({ x: Math.max(5, Math.min(e.clientX, innerWidth - 195)), y: Math.max(5, Math.min(e.clientY, innerHeight - 280)) });
        }}>
          {checks && <input type="checkbox" aria-label="全选当前列表" checked={count === rows.length}
            ref={el => { if (el) el.indeterminate = count > 0 && count !== rows.length; }}
            onChange={e => selectAll(e.target.checked)} />}
          <button className="ordinal" onClick={() => toggleSort("default")} title="恢复默认顺序">#</button>
          {columnsShown.map(k => <div className={"heading " + k} key={k}
            onDragOver={e => e.preventDefault()} onDrop={e => {
              e.preventDefault();
              if (!dragged || dragged === k) return;
              const next = order.filter(c => c !== dragged);
              next.splice(order.indexOf(k), 0, dragged);
              setOrder(next);
            }}>
            <button draggable onDragStart={e => { e.dataTransfer.setData("text/plain", k); drag(k); }}
              onDragEnd={() => drag(undefined)} onClick={() => toggleSort(k)} title={"按" + labels[k] + "排序"}>
              {labels[k]}{sort === k && (descending ? <ArrowDown /> : <ArrowUp />)}
            </button>
            {!mobile && <ColumnDivider label={labels[k]} min={minimum[k]} resize={value => resize({ ...sizes, [k]: value })} />}
          </div>)}
        </div>
        <div className="virtual-list" ref={marquee.list} onDragStart={e => e.preventDefault()} style={{ height: virtual.getTotalSize() }}>
          {virtual.getVirtualItems().map(item => {
            const t = rows[item.index]!;
            const isPlaying = t.id === playing;
            const active = selected.has(t.id);
            const selectionStart = active && !selected.has(rows[item.index - 1]?.id ?? "");
            const selectionEnd = active && !selected.has(rows[item.index + 1]?.id ?? "");
            return <div key={t.id} role="listitem" aria-posinset={item.index + 1} aria-setsize={rows.length}
              className={"song-grid song " + (active ? "selected" : "") +
                (selectionStart ? " selection-start" : "") + (selectionEnd ? " selection-end" : "")}
              style={{ transform: "translateY(" + (item.start - 34) + "px)", height: item.size }}
              onClick={e => { scroll.current?.focus({ preventScroll: true }); select(t, e.metaKey || e.ctrlKey || checks, e.shiftKey); }}
              onDoubleClick={() => play(t)} onContextMenu={e => menu(e, t)}>
              {checks && <input type="checkbox" aria-label={"选择 " + t.title} checked={active}
                onClick={e => e.stopPropagation()} onChange={e => select(t, true, (e.nativeEvent as MouseEvent).shiftKey)}
                onDoubleClick={e => e.stopPropagation()} />}
              <IconButton title={playable(t) ? (isPlaying ? "暂停 " : "播放 ") + t.title : "该文件暂不能播放"}
                className="song-number" disabled={pending || !playable(t)}
                onClick={e => { e.stopPropagation(); play(t); }} onDoubleClick={e => e.stopPropagation()}>
                {isPlaying ? <img alt="" src="/mark.svg" width="17" /> : <span>{item.index + 1}</span>}
                {isPlaying ? <Pause size={15} fill="currentColor" /> : <Play size={14} fill="currentColor" />}
              </IconButton>
              {columnsShown.map(k => k === "title" ?
                <button key={k} className="song-select" aria-pressed={active} title={t.title + " · " + (t.artist || "未知艺术家")}>
                  <SongCover track={t} /><span><strong>{t.title || "未命名"}</strong>{!columnsShown.includes("artist") && <small>{t.artist || "未知艺术家"}</small>}</span>
                  {drafts.has(t.id) && <PencilLine size={14} aria-label="有未写入的草稿" />}
                </button> : <span className={k} key={k} title={String(t[k] || "")}>
                  {k === "duration" && t.duration ? formatTime(t.duration) : t[k] || "—"}
                </span>)}
              <IconButton title={t.title + " 更多操作"} aria-haspopup="menu" className="song-more"
                onClick={e => menu(e, t)} onDoubleClick={e => e.stopPropagation()}><Ellipsis size={17} /></IconButton>
            </div>;
          })}
        </div>
      </div>
    </div>
    <div ref={marquee.box} className="song-marquee" hidden aria-hidden="true" />
    {popup && <div className="song-menu columns-menu" style={{ left: popup.x, top: popup.y }}
      onKeyDown={e => { if (e.key === "Escape") setPopup(undefined); }}>
      {columns.filter(k => k !== "title").map(k => <label key={k} className="check-row">
        <input type="checkbox" checked={!hidden.includes(k)}
          onChange={e => setHidden(e.target.checked ? hidden.filter(h => h !== k) : [...hidden, k])} />{labels[k]}
      </label>)}
      <button onClick={() => { setHidden([]); setOrder(columns); resize({}); setPopup(undefined); }}>恢复默认列</button>
    </div>}
  </div>;
}

function ColumnDivider({ label, min, resize }: { label: string; min: number; resize: (n: number) => void }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [width, set] = useState(min);
  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => { if (entry) set(Math.round(entry.contentRect.width)); });
    observer.observe(ref.current!.parentElement!);
    return () => observer.disconnect();
  }, []);
  return <span ref={ref}><Divider label={label + "列宽"} width={width} resize={resize} min={min} max={680} /></span>;
}
