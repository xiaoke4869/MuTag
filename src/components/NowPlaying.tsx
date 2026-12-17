import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import type { UseQueryResult } from "@tanstack/react-query";
import { DesktopService } from "../mygo";
import { PlayerBackdrop } from "./PlayerBackdrop";
import { WindowIcon } from "./WindowIcon";
import { useActiveLyric, usePlaybackLyrics } from "./usePlaybackLyrics";
import { ChevronDown, GalleryHorizontalEnd, Maximize, Minimize } from "lucide-react";
import { currentWindow } from "mygo-runtime";
import { nativeDesktop, useCommand, useLyricAlignment, usePreference } from "../lib/desktop";
import type { TagSet, Track } from "../lib/services";
import type { Cue } from "../lib/playback-lyrics";
import { Cover, IconButton, Modal } from "./UI";
import "./now-playing.css";

export type PlayerPanel = "scenes" | null;

type Props = {
  panel: PlayerPanel;
  setPanel: (panel: PlayerPanel) => void;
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

function FullScreenControls({ close, panel, setPanel }: Pick<Props, "close" | "panel" | "setPanel">) {
  const [full, setFull] = useState(false);
  const [error, setError] = useState("");
  useCommand(action => { if (action === "mini-error") setError("无法打开小窗"); });
  async function openMini() {
    setError("");
    let pinned = false;
    try { pinned = localStorage.getItem("mutag-mini-pinned") === "true"; } catch { /* Session only. */ }
    try { await DesktopService.openMiniPlayer(pinned); }
    catch { setError("无法打开小窗"); }
  }
  const owned = useRef(false);
  async function change(on: boolean) {
    try {
      if (nativeDesktop) await currentWindow.setFullScreen(on);
      else if (on) await document.documentElement.requestFullscreen();
      else await document.exitFullscreen();
      owned.current = on;
      setFull(on);
      setError("");
    } catch { setError("无法切换全屏"); }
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
    {error && <span role="alert">{error}</span>}
    <div className="now-window-controls">
      <IconButton title="场景模式" aria-expanded={panel === "scenes"}
        onClick={() => setPanel("scenes")}><GalleryHorizontalEnd size={19} /></IconButton>
      {nativeDesktop && <IconButton title="进入小窗" onClick={openMini}><WindowIcon name="mini" /></IconButton>}
      {(nativeDesktop || document.fullscreenEnabled) &&
        <IconButton title={full ? "退出全屏" : "进入全屏"} onClick={() => void change(!full)}>
          {full ? <Minimize size={19} /> : <Maximize size={19} />}
        </IconButton>}
    </div>
  </div>;
}

function ScenePreview({ lyricsOnly = false }: { lyricsOnly?: boolean }) {
  return <span className="now-scene-preview" aria-hidden="true">
    <span className={"now-scene-diagram" + (lyricsOnly ? " centered" : "")}>
      {!lyricsOnly && <Cover className="now-scene-cover" />}
      <span className="now-scene-lines"><i /><i /><i /><i /></span>
    </span>
  </span>;
}

function SyncedLyrics({ cues, position, playing, seek }: Pick<Props, "position" | "playing" | "seek"> & { cues: Cue[] }) {
  const panel = useRef<HTMLDivElement>(null);
  const active = useActiveLyric(cues, position, playing);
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
  const lyrics = usePlaybackLyrics(id, tags.data);
  if (lyrics.cues.length) return <SyncedLyrics cues={lyrics.cues} position={position} playing={playing} seek={seek} />;
  if (lyrics.text) return <div className="plain-lyrics" tabIndex={0} aria-label="歌词">{lyrics.text}</div>;
  return <div className="lyrics-message" role="status">{tags.isPending ? "正在读取歌词…" : tags.isError ? "歌词读取失败" : "暂无歌词"}</div>;
}

export function NowPlaying({ track, coverUrl, close, thumbnail, closing, setExpanded, panel, setPanel, ...props }: Props) {
  const region = useRef<HTMLElement>(null);
  const artwork = useRef<HTMLDivElement>(null);
  const [lyricAlignment] = useLyricAlignment();
  const [savedScene, setScene] = usePreference("player-scene", "album-lyrics");
  const scene = savedScene === "lyrics" ? "lyrics" : "album-lyrics";
  useEffect(() => { if (!closing) region.current?.focus({ preventScroll: true }); }, [closing]);
  useLayoutEffect(() => {
    const panel = region.current!;
    const art = artwork.current!;
    // A reversal must reuse the original endpoints, not the moving artwork's bounds.
    if (scene !== "lyrics" && thumbnail && !art.getAnimations().length) {
      const large = art.getBoundingClientRect();
      const x = thumbnail.left + thumbnail.width / 2 - (large.left + large.width / 2);
      const y = window.innerHeight - thumbnail.bottom - thumbnail.width / 2 - (large.top + large.height / 2);
      art.style.setProperty("--album-origin", `translate(${x}px,${y}px) scale(${thumbnail.width / large.width})`);
      if (!closing) art.getBoundingClientRect(); // Commit the initial transform before transitioning.
    }
    panel.dataset.open = String(!closing);
    if (!closing) return;

    const motion = scene === "lyrics" ? undefined : art.getAnimations()[0];
    if (!motion) { setExpanded(false); return; }
    let active = true;
    const finish = () => { if (active) setExpanded(false); };
    motion.finished.then(finish, finish);
    return () => { active = false; };
  }, [closing, setExpanded, thumbnail, scene]);
  return <section ref={region} inert={closing} className="now-playing" data-scene={scene} tabIndex={-1} aria-label="播放与歌词">
    <PlayerBackdrop url={coverUrl} />
    <FullScreenControls close={close} panel={panel} setPanel={setPanel} />
    <div className="now-stage" style={{ "--lyric-align": scene === "lyrics" ? "center" : lyricAlignment } as CSSProperties}>
      <div className="now-album">
        <div className="now-art" ref={artwork}><Cover key={coverUrl} track={{ ...track, coverUrl }} /></div>
        <div className="now-info">
          <h2>{track.title || "未命名"}</h2>
          <div>{track.artist || "未知艺术家"}{track.album && track.album !== track.title && " · " + track.album}</div>
        </div>
      </div>
      <Lyrics key={props.id} {...props} />
    </div>
    {panel && !closing && <Modal className="now-scene-drawer now-scene-gallery" title="场景模式"
      close={() => setPanel(null)}>
      <div className="now-scene-options" role="group" aria-label="播放器样式">
        <button type="button" aria-pressed={scene === "album-lyrics"} onClick={() => setScene("album-lyrics")}>
          <ScenePreview /><strong>专辑与歌词</strong>
        </button>
        <button type="button" aria-pressed={scene === "lyrics"} onClick={() => setScene("lyrics")}>
          <ScenePreview lyricsOnly /><strong>歌词欣赏</strong>
        </button>
      </div>
    </Modal>}
  </section>;
}
