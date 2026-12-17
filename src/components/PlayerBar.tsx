import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ListMusic, ListOrdered, Pause, Play, Repeat, Repeat1, Shuffle, SkipBack, SkipForward, Volume2, VolumeX, X } from "lucide-react";
import { Cover, IconButton, Modal } from "./UI";
import { usePlayer } from "./usePlayer";
import { Slider } from "./Slider";
import { NowPlaying, type PlayerPanel } from "./NowPlaying";
import { PlayerService, TagsService, type Track } from "../lib/services";
import { usePlay } from "../lib/library";
import { useCommand } from "../lib/desktop";
import { HighlightProgress } from "./HighlightProgress";
import { playbackErrorMessage } from "../lib/error-message";

export function PlayerBar({ expanded, setExpanded }: { expanded: boolean; setExpanded: (open: boolean) => void }) {
  const { query, state, tracks, track, trackId, queue, coverUrl, position, playing, duration, vol,
    control, disabled, refresh, error, setError } = usePlayer();
  const tags = useQuery({
    queryKey: ["tagset", trackId], queryFn: () => TagsService.read(trackId),
    enabled: !!trackId && (!!state?.trackId || expanded), retry: false, gcTime: 0,
  });
  const [queueOpen, setQueueOpen] = useState(false);
  const [panel, setPanel] = useState<PlayerPanel>(null);
  const priorVolume = useRef(0.8);
  const toggleCover = useRef<HTMLButtonElement>(null);
  const [thumbnail, setThumbnail] = useState<{ left: number; bottom: number; width: number }>();
  const [closing, setClosing] = useState(false);
  useEffect(() => {
    if (expanded && !track) setExpanded(false);
  }, [expanded, track, setExpanded]);
  function openPlayer() {
    // The compact bar sits above the navigation on narrow screens.
    if (!expanded) {
      const { left, bottom, width } = toggleCover.current!.querySelector(".cover")!.getBoundingClientRect();
      setThumbnail({ left, bottom: window.innerHeight - bottom, width });
    }
    setClosing(false);
    setExpanded(true);
  }
  function closePlayer() {
    setPanel(null);
    setClosing(true);
    toggleCover.current?.focus({ preventScroll: true });
  }
  const seek = useMutation({
    mutationFn: (v: number) => PlayerService.seek(v), onSuccess: refresh, onError: e => setError(String(e)),
  });
  const volume = useMutation({
    mutationFn: (v: number) => PlayerService.setVolume(v), onSuccess: refresh, onError: e => setError(String(e)),
  });
  const mode = useMutation({
    mutationFn: (v: string) => PlayerService.setMode(v), onSuccess: refresh, onError: e => setError(String(e)),
  });
  useCommand(action => {
    if (action === "mini-error") setError("无法打开歌词小窗");
    if (action === "play" && !disabled) control.mutate("toggle");
    if (action === "queue") setQueueOpen(true);
    if (expanded && ["show-main", "search", "scan", "downloads", "songs", "albums", "artists", "inspector", "settings"].includes(action)) {
      setExpanded(false);
      toggleCover.current?.focus({ preventScroll: true });
    }
  });
  function mute() {
    if (vol > 0) { priorVolume.current = vol; volume.mutate(0); }
    else volume.mutate(priorVolume.current);
  }
  const visible = expanded && !closing;
  const label = visible ? "收起播放界面" : "展开播放与歌词";
  const playMode = state?.mode || "order";
  const modes = ["order", "repeat", "shuffle", "single"];
  const nextMode = modes[(modes.indexOf(playMode) + 1) % modes.length]!;
  const modeLabel = ({ order: "顺序播放", repeat: "列表循环", shuffle: "随机播放", single: "单曲循环" } as Record<string, string>)[playMode] || "顺序播放";
  return <div className={expanded ? "player-expanded" : "player-compact"} data-paused={state?.status === "paused" || undefined}>
    {expanded && track && <NowPlaying id={trackId} track={track} coverUrl={coverUrl} tags={tags}
      panel={panel} setPanel={setPanel}
      position={position} playing={playing} close={closePlayer}
      thumbnail={thumbnail} closing={closing} setExpanded={setExpanded}
      seek={state?.trackId && duration ? seek.mutate : undefined} />}
    <div className="player-bar-area">
      <footer className="player-bar" aria-label="播放器">
        {(error || query.error) && <div className="player-error banner error" role="alert">
          {error || "播放器连接失败"}<IconButton title="关闭播放错误" onClick={() => { setError(""); void refresh(); }}><X size={16} /></IconButton>
        </div>}
        <div className="player-track">
          <button ref={toggleCover} className="cover-toggle" type="button" title={label} aria-label={label}
            aria-expanded={visible} disabled={!track} onClick={visible ? closePlayer : openPlayer}>
            <Cover track={{ coverUrl, title: track?.title || "" }} />
          </button>
          <div>{track ? <strong>{track.title || "未命名"}</strong>
            : <strong>暂无歌曲</strong>}
            <span>{track ? track.artist || "未知艺术家" : "请先添加音乐"}</span>
          </div>
        </div>
        <div className="player-center">
          <div className="player-controls">
            <IconButton title="上一首" disabled={disabled} onClick={() => control.mutate("prev")}><SkipBack size={18} fill="currentColor" /></IconButton>
            <IconButton title={playing ? "暂停" : "播放"} className="play-toggle" disabled={disabled} onClick={() => control.mutate("toggle")}>
              {playing ? <Pause size={22} fill="currentColor" /> : <Play size={22} fill="currentColor" />}
            </IconButton>
            <IconButton title="下一首" disabled={disabled} onClick={() => control.mutate("next")}><SkipForward size={18} fill="currentColor" /></IconButton>
          </div>
          <HighlightProgress key={state?.trackId} trackId={state?.trackId || ""} duration={duration} position={position}
            highlight={state?.highlight} active={!!state && ["playing", "paused"].includes(state.status)} seek={seek.mutate} refresh={refresh} onError={setError} />
        </div>
        <div className="player-end">
          <IconButton title={vol ? "静音" : "取消静音"} onClick={mute} disabled={!!query.error}>
            {vol ? <Volume2 size={19} /> : <VolumeX size={19} />}
          </IconButton>
          <Slider title="音量" value={vol} max={1} step={0.01} commit={volume.mutate} disabled={!!query.error} />
          <span className="player-divider" />
          <IconButton title={modeLabel + "，点击切换"} aria-label={modeLabel + "，点击切换"} disabled={mode.isPending || !!query.error}
            onClick={() => mode.mutate(nextMode)}>
            {playMode === "order" ? <ListOrdered size={19} />
              : playMode === "shuffle" ? <Shuffle size={19} />
                : playMode === "single" ? <Repeat1 size={19} /> : <Repeat size={19} />}
          </IconButton>
          <IconButton title="播放队列" aria-expanded={queueOpen} onClick={() => setQueueOpen(true)}><ListMusic size={21} /></IconButton>
          <small>{state?.queueLength || queue.length}</small>
        </div>
      </footer>
    </div>
    {queueOpen && <Modal className="queue-dialog" title={"播放队列 · " + queue.length} close={() => setQueueOpen(false)}>
      <Queue tracks={tracks} ids={queue} current={state?.trackId} playing={playing} />
    </Modal>}
  </div>;
}

function Queue({ tracks, ids, current, playing }: { tracks: Track[]; ids: string[]; current?: string; playing: boolean }) {
  const play = usePlay();
  const byId = new Map(tracks.map(track => [track.id, track]));
  const rows = ids.flatMap(id => byId.get(id) ?? []);
  return <div className="picker-list">
    {play.error && <p role="alert">{playbackErrorMessage(play.error)}</p>}
    {!rows.length && <p>暂无可播放的歌曲</p>}
    {rows.map(t => <button key={t.id} className={"picker-row " + (t.id === current ? "selected" : "")}
      disabled={play.isPending} onClick={() => play.mutate({ rows, id: t.id })}>
      <Cover track={t} /><span><strong>{t.title}</strong><small>{t.artist}</small></span>
      {playing && t.id === current ? <Pause size={16} /> : <Play size={16} />}
    </button>)}
  </div>;
}
