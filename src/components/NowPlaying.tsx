import { useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { skipToken, useQuery, type UseQueryResult } from "@tanstack/react-query";
import type { TagResult } from "../lib/tag-refresh";
import { ChevronDown, Maximize, Minimize } from "lucide-react";
import { currentWindow } from "mygo-runtime";
import { nativeDesktop, useLyricAlignment } from "../lib/desktop";
import type { TagSet, Track } from "../lib/services";
import { currentCue, playbackLyrics, type Cue } from "../lib/playback-lyrics";
import { Cover, IconButton } from "./UI";
import "./now-playing.css";

type Props = {
  id: string;
  track: Pick<Track, "title" | "artist" | "album">;
  coverUrl: string;
  tags: UseQueryResult<TagSet>;
  position: number;
  playing: boolean;
  close: () => void;
  thumbnail?: { left: number; bottom: number; width: number };
  closing: boolean;
  setExpanded: (open: boolean) => void;
  seek?: (seconds: number) => void;
};

// Average small tiles once. A distant second color keeps warm and cool regions
// distinct even when most of the artwork is a single dark hue.
function sampleColors(image: HTMLImageElement) {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 6;
  const ctx = canvas.getContext("2d")!;
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(image, 0, 0, 6, 6);
  const data = ctx.getImageData(0, 0, 6, 6).data;
  const colors = [];
  for (let i = 0; i < data.length; i += 4) {
    if (data[i + 3]! < 128) continue;
    const r = data[i]!, g = data[i + 1]!, b = data[i + 2]!;
    const light = (r + g + b) / 3;
    const chroma = Math.max(r, g, b) - Math.min(r, g, b);
    colors.push({ r, g, b, light, chroma, css: "rgb(" + [r, g, b].join(",") + ")" });
  }
  if (!colors.length) return;
  const accent = colors.sort((a, b) => b.chroma - a.chroma)[0]!;
  const distance = (c: typeof accent) => Math.hypot(c.r - accent.r, c.g - accent.g, c.b - accent.b) + c.chroma;
  const secondary = colors.sort((a, b) => distance(b) - distance(a))[0]!;
  colors.sort((a, b) => a.light - b.light);
  return [accent.css, secondary.css, colors[Math.floor(colors.length * .72)]!.css, colors[0]!.css];
}

function Backdrop({ url }: { url: string }) {
  const [palette, setPalette] = useState<string[]>();
  useEffect(() => {
    if (!url) { setPalette(undefined); return; }
    const image = new Image();
    image.onload = () => {
      try { setPalette(sampleColors(image)); }
      catch { setPalette(undefined); } // A remote image may disallow canvas access.
    };
    image.onerror = () => setPalette(undefined);
    image.src = url;
    return () => { image.onload = image.onerror = null; };
  }, [url]);
  return <div className="player-backdrop" aria-hidden="true" style={{ backgroundColor: palette?.[3] }}>
    {[0, 1, 2].map(i => <i key={i} style={{ backgroundColor: palette?.[i] }} />)}
  </div>;
}

function FullScreenControls({ close }: Pick<Props, "close">) {
  const [full, setFull] = useState(false);
  const [error, setError] = useState(false);
  const owned = useRef(false);
  async function change(on: boolean) {
    try {
      if (nativeDesktop) await currentWindow.setFullScreen(on);
      else if (on) await document.documentElement.requestFullscreen();
      else await document.exitFullscreen();
      owned.current = on;
      setFull(on);
      setError(false);
    } catch { setError(true); }
  }
  useEffect(() => {
    const sync = async () => {
      const active = nativeDesktop ? await currentWindow.isFullScreen().catch(() => false) : !!document.fullscreenElement;
      if (!active) owned.current = false;
      setFull(active);
    };
    void sync();
    const event = nativeDesktop ? "resize" : "fullscreenchange";
    window.addEventListener(event, sync);
    return () => {
      window.removeEventListener(event, sync);
      if (!owned.current) return;
      if (nativeDesktop) void currentWindow.setFullScreen(false).catch(() => {});
      else if (document.fullscreenElement) void document.exitFullscreen().catch(() => {});
    };
  }, []);
  useEffect(() => {
    function escape(e: KeyboardEvent) {
      if (e.key !== "Escape" || e.defaultPrevented || document.querySelector("dialog[open]")) return;
      e.preventDefault();
      if (full) void change(false);
      else close();
    }
    window.addEventListener("keydown", escape);
    return () => window.removeEventListener("keydown", escape);
  }, [close, full]);
  return <div className="now-toolbar" data-fullscreen={full || undefined}>
    <IconButton title="收起播放器" onClick={close}><ChevronDown size={25} /></IconButton>
    {error && <span role="alert">无法切换全屏</span>}
    {(nativeDesktop || document.fullscreenEnabled) &&
      <IconButton title={full ? "退出全屏" : "进入全屏"} onClick={() => void change(!full)}>
        {full ? <Minimize size={19} /> : <Maximize size={19} />}
      </IconButton>}
  </div>;
}

function SyncedLyrics({ cues, position, playing, seek }: Pick<Props, "position" | "playing" | "seek"> & { cues: Cue[] }) {
  const panel = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(() => currentCue(cues, position));
  // Wake on the next line between player polls. Pauses and seeks reset the timer.
  useLayoutEffect(() => {
    const start = performance.now();
    let timer: number;
    function sync() {
      const seconds = position + (playing ? (performance.now() - start) / 1000 : 0);
      const index = currentCue(cues, seconds);
      setActive(index);
      const next = cues[index + 1];
      if (playing && next && next.time - seconds <= 1) {
        timer = window.setTimeout(sync, Math.ceil((next.time - seconds) * 1000));
      }
    }
    sync();
    return () => window.clearTimeout(timer);
  }, [position, playing, cues]);

  const anchor = Math.min(cues.length - 1, Math.max(0, active));
  const start = Math.max(0, anchor - 1);
  const lastAnchor = useRef(anchor);
  useLayoutEffect(() => {
    const container = panel.current!;
    const rows = Array.from(container.children) as HTMLElement[];
    // Only cascade a normal one-line advance. Seeking and first paint snap
    // straight to the target, even if some of the same rows are reused.
    const advance = anchor === lastAnchor.current + 1;
    lastAnchor.current = anchor;
    function layout() {
      const heights = rows.map(el => el.offsetHeight);
      let y = start === anchor ? 0 : -heights[0]!;
      rows.forEach((row, i) => {
        row.style.setProperty("--lyric-y", y + "px");
        y += heights[i]!;
      });
    }
    // A newly appended row has no previous position. Animating it from
    // translateY(0) would briefly paint it over the current lyric.
    rows.forEach(row => row.toggleAttribute("data-advance", advance && !!row.style.getPropertyValue("--lyric-y")));
    layout();
    const observer = new ResizeObserver(layout);
    rows.forEach(row => observer.observe(row));
    return () => observer.disconnect();
  }, [anchor, start, cues]);

  return <div className="lyrics-window" ref={panel} aria-label="同步歌词">
    {cues.slice(start, anchor + 12).map(({ text, time }, i) => {
      const index = start + i;
      const delta = index - anchor;
      const distance = Math.abs(delta);
      const delay = Math.min(6, delta + 1) * 38;
      const verticalBlur = 5.4 * Math.pow(Math.min(1, distance / 4.6), 1.18);
      return <button key={time} className="lyric-line" type="button" aria-current={index === active}
        data-past={delta < 0 || undefined} disabled={!seek} tabIndex={distance <= 2 ? 0 : -1}
        onClick={() => seek?.(Math.max(0, time))}
        style={{ "--distance": distance, "--delay": delay + "ms", "--vertical-blur": verticalBlur + "px" } as CSSProperties}>
        <span className="lyric-ink"><span>{text}</span></span>
        <span className="lyric-ink" aria-hidden="true" data-text={text} />
        <span className="lyric-ink" aria-hidden="true" data-text={text} />
      </button>;
    })}
  </div>;
}

function Lyrics({ id, tags, position, playing, seek }: Pick<Props, "id" | "tags" | "position" | "playing" | "seek">) {
  const { data: result } = useQuery<TagResult>({ queryKey: ["tag-result", id], queryFn: skipToken, gcTime: Infinity });
  const lyrics = useMemo(() => playbackLyrics(tags.data?.embedded || "", tags.data?.sidecar || "", result?.source),
    [tags.data, result?.source]);
  if (lyrics.cues.length) return <SyncedLyrics cues={lyrics.cues} position={position} playing={playing} seek={seek} />;
  if (lyrics.text) return <div className="plain-lyrics" tabIndex={0} aria-label="歌词">{lyrics.text}</div>;
  return <div className="lyrics-message" role="status">{tags.isPending ? "正在读取歌词…" : tags.isError ? "歌词读取失败" : "暂无歌词"}</div>;
}

export function NowPlaying({ track, coverUrl, close, thumbnail, closing, setExpanded, ...props }: Props) {
  const region = useRef<HTMLElement>(null);
  const artwork = useRef<HTMLDivElement>(null);
  const [lyricAlignment] = useLyricAlignment();
  useEffect(() => { if (!closing) region.current?.focus({ preventScroll: true }); }, [closing]);
  useLayoutEffect(() => {
    const panel = region.current!;
    const art = artwork.current!;
    // A reversal must reuse the original endpoints, not the moving artwork's bounds.
    if (thumbnail && !art.getAnimations().length) {
      const large = art.getBoundingClientRect();
      const x = thumbnail.left + thumbnail.width / 2 - (large.left + large.width / 2);
      const y = window.innerHeight - thumbnail.bottom - thumbnail.width / 2 - (large.top + large.height / 2);
      art.style.setProperty("--album-origin", `translate(${x}px,${y}px) scale(${thumbnail.width / large.width})`);
      if (!closing) art.getBoundingClientRect(); // Commit the initial transform before transitioning.
    }
    panel.dataset.open = String(!closing);
    if (!closing) return;

    const motion = art.getAnimations()[0];
    if (!motion) { setExpanded(false); return; }
    let active = true;
    const finish = () => { if (active) setExpanded(false); };
    motion.finished.then(finish, finish);
    return () => { active = false; };
  }, [closing, setExpanded, thumbnail]);
  return <section ref={region} inert={closing} className="now-playing" tabIndex={-1} aria-label="播放与歌词">
    <Backdrop url={coverUrl} />
    <FullScreenControls close={close} />
    <div className="now-stage" style={{ "--lyric-align": lyricAlignment } as CSSProperties}>
      <div className="now-album">
        <div className="now-art" ref={artwork}><Cover key={coverUrl} track={{ ...track, coverUrl }} /></div>
        <div className="now-info">
          <h2>{track.title || "未命名"}</h2>
          <div>{track.artist || "未知艺术家"}{track.album && track.album !== track.title && " · " + track.album}</div>
        </div>
      </div>
      <Lyrics key={props.id} {...props} />
    </div>
  </section>;
}
