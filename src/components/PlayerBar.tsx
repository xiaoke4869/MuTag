import { useEffect, useMemo, useRef, useState, type CSSProperties } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ListMusic, Pause, Play, SkipBack, SkipForward, Volume2, VolumeX, X } from "lucide-react";
import { Cover, IconButton, Modal } from "./UI";
import { NowPlaying } from "./NowPlaying";
import { TagsService, PlayerService, events, type Track } from "../lib/services";
import { playable, usePlay, useTrackCover, useTracks } from "../lib/library";
import { useCommand } from "../lib/desktop";
import { formatTime } from "../lib/format";

export function Slider({ title, value, max, step, commit, disabled }: {
  title: string; value: number; max: number; step: number;
  commit: (v: number) => void; disabled?: boolean;
}) {
  const [draft, setDraft] = useState<number>();
  const val = draft ?? value;
  // Keep IPC calls out of the high-frequency pointer move path.
  useEffect(() => {
    if (draft === undefined) return;
    const timer = setTimeout(() => { commit(draft); setDraft(undefined); }, 120);
    return () => clearTimeout(timer);
  }, [draft, commit]);
  return <input type="range" min={0} max={max || 1} step={step} aria-label={title}
    value={val} disabled={disabled} onChange={e => setDraft(e.target.valueAsNumber)}
    style={{ "--range-fill": Math.min(100, val / (max || 1) * 100) + "%" } as CSSProperties} />;
}

export function PlayerBar({ expanded, setExpanded }: { expanded: boolean; setExpanded: (open: boolean) => void }) {
  const client = useQueryClient();
  const query = useQuery({
    queryKey: ["player"], queryFn: PlayerService.state,
    refetchInterval: q => q.state.data?.status === "playing" ? 500 : 3000, retry: false,
  });
  useEffect(() => events.player.on(next => { client.setQueryData(["player"], next); }), [client]);
  const { data: tracks = [] } = useTracks();
  const [queueOpen, setQueueOpen] = useState(false);
  const [error, setError] = useState("");
  const priorVolume = useRef(0.8);
  const play = usePlay();
  const state = query.data;
  const playing = state?.status === "playing";
  const current = tracks.find(t => t.id === state?.trackId);
  const { data: ids } = useQuery<string[]>({ queryKey: ["queue"], queryFn: skipToken });
  const defaultQueue = useMemo(() => tracks.filter(playable).map(t => t.id), [tracks]);
  const queue = state?.queueLength && ids ? ids : defaultQueue;
  const track = current ?? (state?.trackId ? state : tracks.find(t => t.id === queue[0]));
  const trackId = state?.trackId || queue[0] || "";
  const coverUrl = useTrackCover(trackId, track?.coverUrl);
  const tags = useQuery({
    queryKey: ["tagset", trackId], queryFn: () => TagsService.read(trackId),
    enabled: !!trackId && (!!state?.trackId || expanded), retry: false, gcTime: 0,
  });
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
    setClosing(true);
    toggleCover.current?.focus({ preventScroll: true });
  }
  const refresh = () => client.invalidateQueries({ queryKey: ["player"] });
  const control = useMutation({
    mutationFn: async (action: "toggle" | "next" | "prev") => {
      if (!state?.trackId) {
        const id = queue[action === "prev" ? queue.length - 1 : action === "next" ? 1 % queue.length : 0];
        if (id) await play.mutateAsync({ rows: tracks, id });
      } else await PlayerService[action]();
    },
    onSuccess: () => { setError(""); void refresh(); }, onError: e => setError(String(e)),
  });
  const seek = useMutation({
    mutationFn: (v: number) => PlayerService.seek(v), onSuccess: refresh, onError: e => setError(String(e)),
  });
  const volume = useMutation({
    mutationFn: (v: number) => PlayerService.setVolume(v), onSuccess: refresh, onError: e => setError(String(e)),
  });
  const position = state?.position ?? 0;
  const duration = state?.duration || track?.duration || 0;
  const vol = state?.volume ?? 0.8;
  const disabled = !!query.error || !track || control.isPending;
  useCommand(action => {
    if (action === "now-playing" && track) openPlayer();
    if (action === "play" && !disabled) control.mutate("toggle");
    if (action === "queue") setQueueOpen(true);
    if (expanded && ["search", "scan", "downloads", "songs", "albums", "artists", "inspector", "settings"].includes(action)) {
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
  return <div className={expanded ? "player-expanded" : "player-compact"} data-paused={state?.status === "paused" || undefined}>
    {expanded && track && <NowPlaying id={trackId} track={track} coverUrl={coverUrl} tags={tags}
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
          <div className="player-progress">
            <span>{formatTime(position)}</span>
            <Slider key={state?.trackId} title="播放进度" value={position} max={duration} step={0.1}
              disabled={!state?.trackId || !duration} commit={seek.mutate} />
            <span>{formatTime(duration)}</span>
          </div>
        </div>
        <div className="player-end">
          <IconButton title={vol ? "静音" : "取消静音"} onClick={mute} disabled={!!query.error}>
            {vol ? <Volume2 size={19} /> : <VolumeX size={19} />}
          </IconButton>
          <Slider title="音量" value={vol} max={1} step={0.01} commit={volume.mutate} disabled={!!query.error} />
          <span className="player-divider" />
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
    {play.error && <p role="alert">{String(play.error)}</p>}
    {!rows.length && <p>暂无可播放的歌曲</p>}
    {rows.map(t => <button key={t.id} className={"picker-row " + (t.id === current ? "selected" : "")}
      disabled={play.isPending} onClick={() => play.mutate({ rows, id: t.id })}>
      <Cover track={t} /><span><strong>{t.title}</strong><small>{t.artist}</small></span>
      {playing && t.id === current ? <Pause size={16} /> : <Play size={16} />}
    </button>)}
  </div>;
}
