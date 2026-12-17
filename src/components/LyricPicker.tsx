import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Pause, Play, RefreshCw, Upload } from "lucide-react";
import { Cover, IconButton } from "./UI";
import { PlayerService, TagsService, type AppSettings, type TagSet, type Track } from "../lib/services";
import { sourceName, timedLyrics } from "../lib/track-utils";
import { lyricPatch, type Targets, type Values } from "../lib/editor";
import type { LyricSource } from "../lib/tag-refresh";
import { currentCue, parseLyrics } from "../lib/playback-lyrics";
import { formatTime } from "../lib/format";
import { playable, usePlay } from "../lib/library";
import { playbackErrorMessage } from "../lib/error-message";
import { Slider } from "./Slider";

export type LyricDraft = Targets & {
  selection: string;
  file?: { name: string; text: string };
};

export function useLyrics(id: string, original: TagSet, settings: AppSettings, values: Values,
  draft: LyricDraft | undefined, enabled: boolean, saved?: LyricSource) {
  const sources = settings.providers.filter(p => p.enabled && ["lrclib","netease"].includes(p.id));
  const { title, artist, album } = values;
  const online = useQuery({
    queryKey: ["lyrics", id, title, artist, album, original.duration, "", sources.map(p => p.id)],
    queryFn: () => TagsService.searchLyrics(id, title, artist, album, ""),
    enabled: enabled && !!title.trim() && !!sources.length, retry: false, staleTime: 300000,
  });
  const rows = [...(online.data?.items ?? [])].sort((a, b) => b.score - a.score);
  const local = [
    { id: "embedded", name: "内嵌歌词", text: original.embedded },
    { id: "sidecar", name: "同名 LRC", text: original.sidecar },
    { id: "file", name: draft?.file?.name ?? "", text: draft?.file?.text ?? "" },
  ].filter(item => item.text);
  const first = rows.find(c => !c.review && !c.instrumental);
  const preferred = saved ? local.find(item => item.id === saved) : first;
  const selection = draft?.selection ?? preferred?.id ?? local[0]?.id ?? "";
  const row = rows.find(c => c.id === selection);
  const chosen = local.find(c => c.id === selection);
  const full = useQuery({
    queryKey: ["lyric-body", id, selection], queryFn: () => TagsService.fetchLyrics(selection),
    enabled: enabled && !!row && !row.text && !row.instrumental, retry: false, staleTime: 300000,
  });
  const text = chosen?.text || (row && !row.instrumental ? row.text || full.data || "" : "");
  const timed = useMemo(() => timedLyrics(text), [text]);
  const rewrite = selection === "embedded" && timed && original.format.toUpperCase() === "MP3";
  const embed = (draft?.embed ?? (!!row && !saved)) && !!text && (rewrite || text !== original.embedded);
  const defaultLrc = settings.writeLrc && !original.hasSidecar;
  const external = timed && (draft?.external ?? (!saved && !!row && defaultLrc)) && text !== original.sidecar;
  const patch = lyricPatch(id, original, text, { embed, external }, rewrite);
  const label = row ? sourceName(row.provider) : chosen?.name ?? "";
  return { rows, online, full, row, local, text, timed, rewrite, defaultLrc, label, patch, available: !!sources.length,
    state: { selection, embed, external, file: draft?.file } };
}

type Props = {
  picker: ReturnType<typeof useLyrics>; original: TagSet; rows: Track[]; track: Track;
  values: Values; coverUrl: string; audio: string; change: (draft: LyricDraft) => void;
};

export function LyricPicker({ picker, track, rows, values, coverUrl, audio, original, change }: Props) {
  const { online, full, text, state, timed, available, row } = picker;
  const input = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const [error, setError] = useState("");
  const [source, setSource] = useState("");
  const providers = [...new Set(picker.rows.map(c => c.provider))];
  const loading = online.isLoading || full.isLoading;
  function choose(selection: string) {
    setError("");
    const local = picker.local.find(c => c.id === selection);
    change({ ...state, selection, embed: !local || selection === "file",
      external: local && selection !== "file" ? false : picker.defaultLrc });
    list.current?.closest(".edit-scroll")?.scrollTo(0, 0);
  }
  async function load(f?: File) {
    if (!f) return;
    try {
      if (f.size > 8 * 1024 * 1024) throw Error("歌词文件不能超过 8 MB");
      const data = await f.arrayBuffer();
      let body: string;
      try { body = new TextDecoder("utf-8", { fatal: true }).decode(data); }
      catch { body = new TextDecoder("gb18030", { fatal: true }).decode(data); }
      if (!body.trim() || body.includes("\0")) throw Error("请导入有效的 LRC 或 TXT 文件");
      if (!input.current) return;
      setError("");
      change({ ...state, selection: "file", file: { name: f.name, text: body }, embed: true, external: picker.defaultLrc });
      list.current?.closest(".edit-scroll")?.scrollTo(0, 0);
    } catch (e) { setError(String(e)); }
  }
  function version(id: string, name: string, info: string, score?: number) {
    return <button type="button" className="lyric-version" key={id} onClick={() => choose(id)} aria-pressed={id === state.selection}>
      <span className="match-check"><Check size={12} /></span>
      <span><strong>{name}</strong><small>{info}</small></span>
      {score !== undefined && <b>{Math.round(score * 100)}%</b>}
    </button>;
  }
  return <div className="edit-body lyrics-layout">
    <div className="lyric-choices" ref={list}>
      <div className="lyric-record">
        <Cover track={{ title: values.title, coverUrl }} />
        <div><h1>{values.title || "未命名"}</h1><p>{[values.artist, values.album].filter(Boolean).join(" · ")}</p><small>{audio}</small></div>
      </div>
      <div className="versions">
        <div className="versions-heading">
          <h2>歌词版本</h2>
          {providers.length > 1 && <select aria-label="歌词来源" value={source} onChange={e => setSource(e.target.value)}>
            <option value="">全部来源</option>
            {providers.map(id => <option key={id} value={id}>{sourceName(id)}</option>)}
          </select>}
          <input hidden ref={input} type="file" accept=".lrc,.txt" aria-label="选择歌词文件"
            onChange={e => { void load(e.target.files?.[0]); e.target.value = ""; }} />
          <button type="button" className="button secondary" onClick={() => input.current?.click()}><Upload size={14} />导入歌词</button>
          <IconButton title="重新查询歌词" disabled={online.isFetching || !values.title.trim() || !available}
            onClick={() => void online.refetch()}><RefreshCw size={15} className={online.isFetching ? "spin" : ""} /></IconButton>
        </div>
        {picker.rows.filter(c => !source || !providers.includes(source) || source === c.provider).map(c => version(c.id, [sourceName(c.provider), c.title].join(" · "),
          [c.artist, c.album, c.instrumental ? "纯音乐" : c.synced ? "逐行 LRC" : c.text ? "纯文本" : "",
            c.duration ? formatTime(c.duration) : "", c.review].filter(Boolean).join(" · "), c.score))}
        {!available ? <p>未启用歌词来源，可导入本地歌词。</p> :
          !loading && !picker.rows.length && <p>未找到匹配歌词，可导入本地歌词。</p>}
        {[error, online.error?.message, ...(online.data?.warnings ?? [])].filter(Boolean).map(msg => <p role="alert" className="warn" key={msg}>{msg}</p>)}
        {!!picker.local.length && <small className="local-caption">本地歌词</small>}
        {picker.local.map(c => version(c.id, c.name, timedLyrics(c.text) ? "逐行 LRC" : "纯文本"))}
        <div className="lyric-destinations">
          <label><input type="checkbox" checked={state.embed} disabled={!text || (!picker.rewrite && text === original.embedded)}
            onChange={e => change({ ...state, embed: e.target.checked })} />{picker.rewrite ? "重写内嵌同步歌词" : "写入内嵌歌词"}</label>
          <label><input type="checkbox" checked={state.external} disabled={!timed || text === original.sidecar}
            onChange={e => change({ ...state, external: e.target.checked })} />{original.hasSidecar ? "替换同名 LRC" : "另存同名 LRC"}</label>
        </div>
        <small>{picker.patch.lyrics ? "仅保存歌词，标签草稿保持不变。" : "当前仅预览，未选择新的写入内容。"}</small>
      </div>
    </div>
    <div className="lyric-reader">
      {text ? <Reader text={text} label={picker.label} track={track} rows={rows} /> :
        <div className="empty-state">{loading ? "正在获取歌词…" : row?.instrumental ? "该版本为纯音乐" :
          full.error ? <><p className="error">{String(full.error)}</p><button className="button secondary" type="button" onClick={() => void full.refetch()}>重试</button></> :
          row ? "该版本暂无歌词" : "请选择歌词版本或导入本地文件"}</div>}
    </div>
  </div>;
}

function Reader({ text, label, track, rows }: { text: string; label: string; track: Track; rows: Track[] }) {
  const [raw, setRaw] = useState(false);
  const parsed = useMemo(() => parseLyrics(text), [text]);
  const panel = useRef<HTMLDivElement>(null);
  const client = useQueryClient();
  const play = usePlay();
  const { data: player } = useQuery({ queryKey: ["player"], queryFn: PlayerService.state, staleTime: Infinity });
  const current = player?.trackId === track.id && player.status !== "stopped";
  const playing = current && player.status === "playing";
  const position = current ? player.position : 0;
  const duration = current && player.duration || track.duration;
  const seek = useMutation({
    mutationFn: async (time: number) => {
      if (!current) await play.mutateAsync({ rows, id: track.id });
      if (client.getQueryData<typeof player>(["player"])?.trackId === track.id) {
        await PlayerService.seek(Math.min(duration || time, Math.max(0, time)));
      }
    },
    onSettled: () => client.invalidateQueries({ queryKey: ["player"] }),
  });
  const disabled = !playable(track) || play.isPending || seek.isPending;
  const active = currentCue(parsed.cues, position);
  useLayoutEffect(() => {
    const node = panel.current;
    if (!node) return;
    const line = node.children[active] as HTMLElement | undefined;
    node.scrollTop = !raw && line ? line.offsetTop - (node.clientHeight - line.offsetHeight) * .43 : 0;
  }, [raw, active, parsed]);
  return <>
    <div className="reader-head">
      <div><h2>歌词预览</h2><small>{label} · {parsed.cues.length ? "LRC · " + parsed.cues.length + " 行" : "纯文本"}</small></div>
      <div className="segments">
        <button type="button" aria-pressed={!raw} onClick={() => setRaw(false)}>逐行</button>
        <button type="button" aria-pressed={raw} onClick={() => setRaw(true)}>原文</button>
      </div>
    </div>
    <div className="lyric-lines" ref={panel} tabIndex={0} aria-label="歌词全文">
      {raw || !parsed.cues.length ? <pre className={raw ? "raw" : ""}>{raw ? text : parsed.text || text}</pre> :
        parsed.cues.map((cue, i) => <button key={cue.time} type="button" disabled={disabled}
          aria-current={active === i} onClick={() => seek.mutate(cue.time)}>
          <time>{formatTime(cue.time).padStart(5, "0")}</time>{cue.text}
        </button>)}
    </div>
    <div className="reader-player">
      <IconButton className="primary" title={playing ? "暂停预览" : "播放预览"} disabled={disabled} onClick={() => play.mutate({ rows, id: track.id })}>
        {playing ? <Pause size={15} fill="currentColor" /> : <Play size={15} fill="currentColor" />}
      </IconButton>
      <span>{formatTime(position)}</span>
      <Slider title="歌词预览进度" value={position} max={duration} step={0.1} disabled={disabled || !duration} commit={seek.mutate} />
      <span>{formatTime(duration)}</span>
    </div>
    {(play.error || seek.error) && <p className="error" role="alert">{playbackErrorMessage(play.error || seek.error)}</p>}
  </>;
}
