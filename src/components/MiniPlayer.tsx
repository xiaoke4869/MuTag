import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Pause, Play, SkipBack, SkipForward, X } from "lucide-react";
import { currentWindow, event } from "mygo-runtime";
import { useMutation, useQuery } from "@tanstack/react-query";
import { DesktopService } from "../mygo";
import { PlayerService, TagsService } from "../lib/services";
import { nativeDesktop, useLyricAlignment, useMedia, usePreference } from "../lib/desktop";
import { miniLyrics, scrollTiming } from "../lib/mini-lyrics";
import { lyricCharacters, miniCharacterMotion, miniLyricEffect, type MiniLyricEffect } from "../lib/mini-lyrics-motion";
import { miniBackground } from "../lib/mini-player-settings";
import { formatTime } from "../lib/format";
import { Slider } from "./Slider";
import { PlayerBackdrop } from "./PlayerBackdrop";
import { IconButton } from "./UI";
import { WindowIcon } from "./WindowIcon";
import { usePlayer } from "./usePlayer";
import { useActiveLyric, usePlaybackLyrics } from "./usePlaybackLyrics";
import "./now-playing.css";
import "./mini-player.css";

type LineProps = {
  text: string;
  position: number;
  playing: boolean;
  start: number;
  end: number;
};

function CurrentLine({ text, position, playing, start, end }: LineProps) {
  const row = useRef<HTMLDivElement>(null);
  const ink = useRef<HTMLSpanElement>(null);
  const reduced = useMedia("(prefers-reduced-motion:reduce)");
  const [overflow, setOverflow] = useState(0);
  useLayoutEffect(() => {
    const box = row.current!, content = ink.current!;
    const measure = () => setOverflow(Math.max(0, content.offsetWidth - box.clientWidth));
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(box);
    observer.observe(content);
    return () => observer.disconnect();
  }, [text]);

  const motion = useRef<Animation | null>(null);
  useLayoutEffect(() => {
    if (!overflow || reduced) return;
    const animation = row.current!.animate([
      { "--mini-offset": "0px" }, { "--mini-offset": overflow + "px" },
    ], { ...scrollTiming(start, end, overflow), fill: "both", easing: "ease-in-out" });
    motion.current = animation;
    return () => { animation.cancel(); motion.current = null; };
  }, [overflow, reduced, start, end]);
  useLayoutEffect(() => {
    const animation = motion.current;
    if (!animation) return;
    const elapsed = Math.max(0, (position - start) * 1000);
    // Do not restart an already completed scroll on the next player poll.
    const limit = Number(animation.effect!.getComputedTiming().endTime);
    const time = Math.min(elapsed, limit);
    if (!playing || Math.abs(Number(animation.currentTime) - time) > 80) animation.currentTime = time;
    if (!playing) animation.pause();
    else if (animation.playState === "paused" && time < limit) animation.play();
  }, [position, playing, start, end, reduced, overflow]);

  const characters = lyricCharacters(text);
  const content = characters.map((character, index) => <span className="mini-glyph" key={index}>{character}</span>);
  return <div ref={row} className="mini-current" data-overflow={!!overflow || undefined} role="paragraph" aria-label={text}
    style={{ "--mini-overflow": overflow + "px" } as React.CSSProperties}>
    <div aria-hidden="true"><span className="mini-line-track" ref={ink}>{content}</span></div>
    {!!overflow && <>
      <div aria-hidden="true"><span className="mini-line-track">{content}</span></div>
      <div aria-hidden="true"><span className="mini-line-track">{content}</span></div>
    </>}
  </div>;
}

type LyricsProps = {
  id: string;
  title: string;
  duration: number;
  position: number;
  playing: boolean;
  effect: MiniLyricEffect;
};

function MiniLyrics({ id, title, duration, position, playing, effect }: LyricsProps) {
  const { data } = useQuery({
    queryKey: ["playback-text", id], enabled: !!id, retry: false, gcTime: 0,
    queryFn: () => TagsService.playbackText(id),
  });
  const { cues } = usePlaybackLyrics(id, data);
  const active = useActiveLyric(cues, position, playing);
  const { text, following, start, end } = miniLyrics(cues, active, title, duration);
  const [alignment] = useLyricAlignment();
  const panel = useRef<HTMLDivElement>(null);
  const reduced = useMedia("(prefers-reduced-motion:reduce)");
  const previous = useRef({ active, effect });
  useLayoutEffect(() => {
    const box = panel.current!;
    const layout = () => {
      const height = parseFloat(getComputedStyle(box).lineHeight);
      box.toggleAttribute("data-two", box.clientHeight >= Math.ceil(2 * height));
    };
    layout();
    const observer = new ResizeObserver(layout);
    observer.observe(box);
    return () => observer.disconnect();
  }, []);
  useLayoutEffect(() => {
    const advance = previous.current.active + 1 === active;
    const changed = previous.current.effect !== effect;
    previous.current = { active, effect };
    if (reduced || (!advance && !changed) || (!playing && !changed)) return;
    const tracks = panel.current!.querySelectorAll(".mini-line-track");
    // Short cues must become readable before the next line arrives.
    const scale = end > start ? Math.min(1, (end - start) * 1000 * .8 / 1160) : 1;
    const animations: Animation[] = [];
    tracks.forEach(track => Array.from(track.children).forEach((glyph, index, chars) => {
      const { keyframes, delay, duration } = miniCharacterMotion(effect, index, chars.length);
      animations.push(glyph.animate(keyframes, { delay: delay * scale, duration: duration * scale, fill: "backwards", easing: "linear" }));
    }));
    return () => animations.forEach(animation => animation.cancel());
  }, [active, effect, reduced, playing, text, start, end]);
  return <div className="mini-lyrics" ref={panel} data-align={alignment} data-effect={effect} aria-label="当前歌词">
    <div>
      <CurrentLine key={active} text={text} position={position} playing={playing} start={start} end={end} />
      {following && <div className="mini-following">{following}</div>}
    </div>
  </div>;
}

export function MiniPlayer() {
  const { state, track, trackId, duration, position, playing, coverUrl, control, disabled, query, refresh, error, setError } = usePlayer(true);
  const [pinned, setPinned] = useState(false);
  const [controlsArmed, setControlsArmed] = useState(false);
  const [savedEffect] = usePreference<string>("mini-lyrics-effect", "focus-original");
  const effect = miniLyricEffect(savedEffect);
  const [background] = usePreference("mini-background", true);
  const [savedBackground] = usePreference<string>("mini-background-style", "flow");
  const backgroundStyle = miniBackground(savedBackground);
  const seek = useMutation({
    mutationFn: (value: number) => PlayerService.seek(value),
    onSuccess: refresh, onError: e => setError(String(e)),
  });
  const root = useRef<HTMLElement>(null);
  const fail = (e: unknown) => setError(String(e));
  const restore = () => {
    if (nativeDesktop) void DesktopService.showMainWindow().catch(fail);
    else window.open("/", "mutag-main");
  };
  const ready = useRef(false);
  useEffect(() => {
    if (!nativeDesktop || ready.current || query.isPending) return;
    ready.current = true;
    void currentWindow.isAlwaysOnTop().then(setPinned, fail);
    void DesktopService.miniPlayerReady().catch(fail);
  }, [query.isPending]);
  useEffect(() => {
    function keys(e: KeyboardEvent) {
      if (e.defaultPrevented || e.isComposing) return;
      if (e.key === "Escape") restore();
      if (e.code === "Space" && !disabled && !(e.target as HTMLElement)?.closest("button,input")) {
        e.preventDefault();
        control.mutate("toggle");
      }
    }
    window.addEventListener("keydown", keys);
    return () => window.removeEventListener("keydown", keys);
  });
  useEffect(() => {
    let timer: number;
    function resize() {
      root.current?.toggleAttribute("data-sizing", true);
      clearTimeout(timer);
      timer = window.setTimeout(() => root.current?.removeAttribute("data-sizing"), 220);
    }
    window.addEventListener("resize", resize);
    return () => { clearTimeout(timer); window.removeEventListener("resize", resize); };
  }, []);
  useEffect(() => {
    const node = root.current!;
    // Some WebViews focus the first button when a new window is created.
    // That is not user keyboard navigation and should not leave a focus ring
    // on the pin control on the first show.
    if (node.contains(document.activeElement)) {
      (document.activeElement as HTMLElement).blur();
    }
    let keyboardNavigation = false;
    let nativeHovered = false;
    const enter = () => {
      keyboardNavigation = false;
      setControlsArmed(true);
    };
    const leave = () => {
      if (!keyboardNavigation) setControlsArmed(false);
    };
    const blur = () => { keyboardNavigation = false; setControlsArmed(nativeHovered); };
    const keys = (event: KeyboardEvent) => {
      if (event.key === "Tab") { keyboardNavigation = true; setControlsArmed(true); }
    };
    const pointerDown = () => { keyboardNavigation = false; setControlsArmed(true); };
    node.addEventListener("pointerenter", enter);
    node.addEventListener("pointermove", enter);
    node.addEventListener("pointerleave", leave);
    node.addEventListener("pointerdown", pointerDown);
    // AppKit tracks the pointer even while this window is inactive.
    const offHover = nativeDesktop ? event<boolean>("mini-hover").on(hovered => {
      nativeHovered = hovered;
      keyboardNavigation = false;
      setControlsArmed(hovered);
    }) : undefined;
    window.addEventListener("blur", blur);
    window.addEventListener("keydown", keys);
    return () => {
      offHover?.();
      node.removeEventListener("pointerenter", enter);
      node.removeEventListener("pointermove", enter);
      node.removeEventListener("pointerleave", leave);
      node.removeEventListener("pointerdown", pointerDown);
      window.removeEventListener("blur", blur);
      window.removeEventListener("keydown", keys);
    };
  }, []);
  async function togglePin() {
    try {
      await currentWindow.setAlwaysOnTop(!pinned);
      const value = await currentWindow.isAlwaysOnTop();
      setPinned(value);
      try { localStorage.setItem("mutag-mini-pinned", String(value)); } catch { /* Session only. */ }
    } catch (e) { fail(e); }
  }
  return <section className="mini-player" ref={root} data-controls-armed={controlsArmed || undefined} data-background={background ? backgroundStyle : "none"} aria-label="小窗播放器">
    {background && <>
      {backgroundStyle === "flow" || backgroundStyle === "gradient" ? <PlayerBackdrop url={coverUrl} />
        : backgroundStyle === "artwork" && <div className="mini-artwork" aria-hidden="true"
          style={coverUrl ? { backgroundImage: `url(${JSON.stringify(coverUrl)})` } : undefined} />}
    </>}
    <MiniLyrics key={trackId} id={trackId} title={track?.title || ""}
      duration={duration} position={position} playing={playing} effect={effect} />
    <div className="mini-window">
      <IconButton title={pinned ? "取消置顶" : "置顶"} aria-pressed={pinned} disabled={!nativeDesktop} onClick={togglePin}>
        <WindowIcon name={pinned ? "pinned" : "pin"} />
      </IconButton>
      <IconButton title="最小化" disabled={!nativeDesktop} onClick={() => void currentWindow.minimize().catch(fail)}>
        <WindowIcon name="minimize" />
      </IconButton>
      <IconButton title="显示主窗口" onClick={restore}><WindowIcon name="restore" /></IconButton>
      <IconButton title="关闭小窗" onClick={() => {
        if (nativeDesktop) void currentWindow.close().catch(fail);
        else window.close();
      }}><X size={16} /></IconButton>
    </div>
    <div className="mini-controls">
      <div className="mini-transport">
        <IconButton title="上一首" disabled={disabled} onClick={() => control.mutate("prev")}><SkipBack size={22} fill="currentColor" /></IconButton>
        <IconButton className="mini-toggle" title={playing ? "暂停" : "播放"} disabled={disabled} onClick={() => control.mutate("toggle")}>
          {playing ? <Pause size={22} fill="currentColor" /> : <Play size={22} fill="currentColor" />}
        </IconButton>
        <IconButton title="下一首" disabled={disabled} onClick={() => control.mutate("next")}><SkipForward size={22} fill="currentColor" /></IconButton>
      </div>
      <div className="mini-progress">
        <span>{formatTime(Math.min(duration, Math.max(0, position)))}</span>
        <Slider key={trackId} title="小窗播放进度" value={Math.min(duration, Math.max(0, position))}
          max={duration} step={0.1} commit={seek.mutate} disabled={!state?.trackId || !duration || !!query.error} />
        <span>{formatTime(duration)}</span>
      </div>
    </div>
    {(error || query.error) && <button className="mini-error" role="alert" onClick={() => { setError(""); void query.refetch(); }}>
      {error || "播放器连接失败，点击重试"}
    </button>}
  </section>;
}
