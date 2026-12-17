import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { applyCandidate, tagPatch, type Values } from "../lib/editor";
import { useTrackCover } from "../lib/library";
import { refreshWrittenTrack, type TagResult } from "../lib/tag-refresh";
import "./tag-editor.css";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, Check, ChevronLeft, ChevronRight, Columns2, Info, RefreshCw, RotateCcw, TriangleAlert, Tags, TextQuote, X } from "lucide-react";
import { Cover, IconButton, Modal, QueryState } from "./UI";
import { isPreview, SettingsService, TagsService, type AppSettings, type TagCandidate, type TagPatch, type TagSet, type Track } from "../lib/services";
import { LyricPicker, useLyrics, type LyricDraft } from "./LyricPicker";
import { sourceName, fileName, tagKeys, tagLabels, type TagKey } from "../lib/track-utils";
import { formatBytes, formatTime } from "../lib/format";
import { command, reportDrafts, useCommand } from "../lib/desktop";

type Draft = {
  lyric?: LyricDraft;
  manual: Partial<Values>; candidate?: TagCandidate | null; overwrite: boolean; policyChosen?: boolean;
  cover: boolean; artwork?: TagCandidate; lookup: Values;
};

// Never put file metadata or lyrics in localStorage. Keep drafts alive across route changes.
const drafts = new Map<string, Draft>();
let dirty = new Set<string>();
const listeners = new Set<() => void>();
function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}
export function useDrafts() { return useSyncExternalStore(subscribe, () => dirty); }
export function clearDrafts(ids?: string[]) {
  if (!drafts.size) return;
  if (ids) ids.forEach(id => drafts.delete(id));
  else drafts.clear();
  const hadDrafts = dirty.size > 0;
  dirty = new Set(drafts.keys());
  if (hadDrafts !== !!dirty.size) reportDrafts(!!dirty.size);
  listeners.forEach(listener => listener());
}
function remember(id: string, value?: Draft) {
  if (value) drafts.set(id, value);
  else drafts.delete(id);
  if (dirty.has(id) === !!value) return;
  const hadDrafts = dirty.size > 0;
  dirty = new Set(drafts.keys());
  if (hadDrafts !== !!dirty.size) reportDrafts(!!dirty.size);
  listeners.forEach(listener => listener());
}

type Page = "标签" | "歌词";
type Navigation = { rows: Track[]; initialIndex: number; close: (last: Track) => void };

export function TagEditor({ rows, initialIndex, close }: Navigation) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [index, setIndex] = useState(initialIndex);
  const [page, setPage] = useState<Page>("标签");
  const track = rows[index]!;
  const settings = useQuery({ queryKey: ["settings"], queryFn: SettingsService.get });
  const tags = useQuery({
    queryKey: ["tagset", track.id], queryFn: () => TagsService.read(track.id),
    enabled: track.status !== "missing", staleTime: 0, gcTime: 0,
  });
  useEffect(() => {
    const node = dialog.current!;
    node.showModal();
    return () => node.close();
  }, []);
  const busy = () => !!dialog.current?.querySelector("[aria-busy=true]");
  useCommand(action => { if (action === "inspector" && !busy()) close(track); });
  function go(next: number) {
    if (next >= 0 && next < rows.length && !busy()) setIndex(next);
  }
  const navigation = <div className="edit-nav">
    <div className="edit-pager">
      <IconButton title="返回曲库" onClick={() => close(track)}><X size={18} /></IconButton>
      <img src="/mark.svg" alt="" /><strong>MuTag</strong>
      <IconButton title="上一首歌曲" disabled={!index} onClick={() => go(index - 1)}><ChevronLeft size={17} /></IconButton>
      <span>{index + 1} / {rows.length}</span>
      <IconButton title="下一首歌曲" disabled={index === rows.length - 1} onClick={() => go(index + 1)}><ChevronRight size={17} /></IconButton>
    </div>
    <div className="segments">
      <button type="button" aria-pressed={page === "标签"} onClick={() => setPage("标签")}><Tags size={15} />标签</button>
      <button type="button" aria-pressed={page === "歌词"} onClick={() => setPage("歌词")}><TextQuote size={15} />歌词</button>
    </div>
  </div>;
  const fallback = <div className="edit-bar">{navigation}</div>;
  return <dialog className="tag-workspace" ref={dialog} aria-label="标签编辑"
    onCancel={e => {
      if (e.target !== e.currentTarget) return;
      e.preventDefault();
      if (!busy()) close(track);
    }}
    onKeyDown={e => {
      if (e.defaultPrevented || e.nativeEvent.isComposing || (e.target as HTMLElement).closest("dialog") !== dialog.current) return;
      const editing = (e.target as HTMLElement).closest("input,textarea,select");
      if (e.metaKey || e.ctrlKey) {
        const action = ({ i: "inspector", s: "save", z: editing ? "" : "undo" } as Record<string, string>)[e.key.toLowerCase()];
        if (action && !e.shiftKey) { e.preventDefault(); command(action); }
      } else if (!editing && ["ArrowUp", "ArrowDown"].includes(e.key) && !(e.target as HTMLElement).closest(".lyric-lines")) {
        e.preventDefault();
        go(index + (e.key === "ArrowUp" ? -1 : 1));
      }
    }}>
    {track.status === "missing" ? <>{fallback}<p className="empty-state error">文件缺失，请恢复后重新扫描。</p></> :
      !tags.data || !settings.data || tags.error || settings.error ?
        <>{fallback}<QueryState query={settings}><QueryState query={tags}>{null}</QueryState></QueryState></> :
        <EditForm key={track.id} track={track} rows={rows} original={tags.data} settings={settings.data} page={page} navigation={navigation} />}
  </dialog>;
}

function EditForm({ track, rows, original, settings, page, navigation }: {
  track: Track; rows: Track[]; original: TagSet; settings: AppSettings; page: Page; navigation: React.ReactNode;
}) {
  const client = useQueryClient();
  const form = useRef<HTMLFormElement>(null);
  const scroll = useRef<HTMLDivElement>(null);
  const before = Object.fromEntries(tagKeys.map(k =>
    [k, k === "album" && original[k] === "未整理" ? "" : String(original[k] || "")]
  )) as Values;
  const noticeKey = ["tag-result", track.id];
  const { data: notice } = useQuery<TagResult>({ queryKey: noticeKey, queryFn: skipToken, gcTime: Infinity });
  const defaults: Draft = { manual: {}, overwrite: settings.writePolicy === "overwrite", cover: true, lookup: before };
  const [draft, setDraft] = useState<Draft>(() => drafts.get(track.id) ?? { ...defaults, candidate: notice && notice.page !== "歌词" ? null : undefined });
  const [modal, setModal] = useState<"标签改动" | "文件信息" | "封面预览">();
  const [enableId, setEnableId] = useState("");
  const [source, setSource] = useState("");
  const [ready, setReady] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setReady(true), 350);
    return () => clearTimeout(timer);
  }, []);
  const lyrics = page === "歌词";
  const { lookup, manual, overwrite } = draft;
  const enabled = (id: string) => settings.providers.some(p => p.id === id && p.enabled);
  const providers = settings.providers.filter(p => ["musicbrainz", "netease"].includes(p.id));
  const sources = providers.filter(p => p.enabled);
  const enableSource = useMutation({
    mutationFn: async (id: string) => {
      const current = await SettingsService.get();
      const next = { ...current, providers: current.providers.map(p => p.id === id ? { ...p, enabled: true } : p) };
      await SettingsService.save(next);
      return next;
    },
    onSuccess: (next, id) => {
      client.setQueryData(["settings"], next);
      setEnableId("");
      setSource(id);
      change({ lookup: values, candidate: undefined, artwork: undefined });
      setReady(true);
    },
  });
  const candidates = useQuery({
    queryKey: ["candidates", track.id, lookup.title, lookup.artist, lookup.album, original.duration, "", sources.map(p => p.id), enabled("coverart")],
    queryFn: () => TagsService.searchTags(track.id, lookup.title, lookup.artist, lookup.album, ""),
    retry: false, staleTime: 300000, enabled: ready && !!sources.length && !!lookup.title && !lyrics,
  });
  const options = [...(candidates.data?.items ?? [])].sort((a,b) => b.score - a.score);
  const choices = source ? options.filter(c => c.provider === source) : options;
  // An automatic preview alone must not create an unsaved draft.
  const selected = draft.candidate === undefined ? choices[0] : draft.candidate ?? undefined;
  const release = useQuery({
    queryKey: ["release", track.id, lookup.title, lookup.artist, lookup.album, selected?.id, enabled("coverart")],
    queryFn: () => TagsService.release(track.id, lookup.title, lookup.artist, lookup.album, selected!.id),
    enabled: !isPreview && enabled("musicbrainz") && selected?.provider === "musicbrainz" && !!selected.releaseId && !selected.trackNo,
    staleTime: 900000, retry: false,
  });
  const candidate = release.data ?? selected;
  const artistReview = candidate?.review === "歌手待核对";
  const artistEdited = manual.artist !== undefined && manual.artist.trim() !== lookup.artist.trim();
  const values = applyCandidate(before, candidate, overwrite, manual);
  const canCover = (c: TagCandidate) => c.coverUrl && enabled(c.provider) && (c.provider !== "musicbrainz" || enabled("coverart"));
  const covers = [...new Map(options.filter(canCover).map(c => [c.coverUrl, c])).values()];
  const artwork = draft.artwork ?? candidate;
  const coverUrl = draft.cover && artwork && canCover(artwork) ? artwork.coverUrl : "";
  const local = useTrackCover(track.id, track.coverUrl);
  const preview = coverUrl ? artwork?.previewUrl || coverUrl : local;
  const tags = tagPatch(track.id, before, values, coverUrl);
  const changes = Object.keys(tags.fields) as TagKey[];
  const count = changes.length + Number(!!coverUrl);
  const picker = useLyrics(track.id, original, settings, values, draft.lyric, lyrics,
    notice?.source ?? (notice?.page === "歌词" ? "embedded" : undefined));
  const pending = lyrics ? !!picker.patch.lyrics : !!count;
  const undo = notice?.undo && (notice.page ?? "标签") === page;
  const save = useMutation({
    mutationKey: ["tag-write", track.id],
    mutationFn: (patch: TagPatch | undefined) => patch ? TagsService.apply(patch) : TagsService.undo(track.id).then(() => ""),
    onSuccess: async (warning, patch) => {
      const text = warning || (!patch ? "已撤销上次写入" : isPreview ? "示例" + page + "已更新" : "已写入" + page);
      await Promise.all([
        refreshWrittenTrack(client, track.id, patch, { text, warn: !!warning, page }),
        client.invalidateQueries({ queryKey: ["tracks"] }),
      ]);
      const fresh = client.getQueryData<TagSet>(["tagset", track.id]);
      setDraft(old => lyrics ? { ...old, lyric: undefined } : {
        ...defaults, lookup: fresh ? { ...before, title: fresh.title, artist: fresh.artist, album: fresh.album } : before,
        candidate: null, lyric: old.lyric,
      });
    },
  });
  const busy = save.isPending;
  const locked = busy || !pending || (!lyrics && release.isFetching);
  useEffect(() => {
    if (busy) return;
    const tagEdits = draft.candidate || draft.artwork || (count && Object.keys(manual).length);
    const lyricEdits = draft.lyric && (draft.lyric.file || draft.lyric.embed || draft.lyric.external);
    remember(track.id, tagEdits || lyricEdits ? draft : undefined);
  }, [draft, count, track.id, busy]);
  function change(patch: Partial<Draft>) {
    setDraft({ ...draft, ...patch });
    save.reset();
  }
  function edit(key: TagKey, value: string) {
    change({ manual: { ...manual, [key]: value } });
  }
  function selectSource(id: string) {
    if (id && !enabled(id)) {
      enableSource.reset();
      setEnableId(id);
      return;
    }
    setSource(id);
    if (id && selected?.provider !== id) change({ candidate: undefined, artwork: undefined });
  }
  function search() {
    setReady(true);
    change({ lookup: values, candidate: undefined, artwork: undefined });
    if (lookup.title === values.title && lookup.artist === values.artist && lookup.album === values.album) void candidates.refetch();
  }
  function restore() {
    if (lyrics) change({ lyric: { selection: notice?.source ?? (original.embedded ? "embedded" : original.sidecar ? "sidecar" : ""), embed: false, external: false } });
    else change({ ...defaults, candidate: null, artwork: undefined });
  }
  useCommand(action => {
    if (busy) return;
    if (action === "save" && !locked) form.current?.requestSubmit();
    if (action === "undo" && undo) save.mutate(undefined);
  });
  const audio = [track.format, track.sampleRate && track.sampleRate / 1000 + " kHz", track.bitrate && track.bitrate + " kbps",
    formatTime(original.duration || track.duration)].filter(Boolean).join("  ·  ");
  return <>
    <form className="edit-form" ref={form} onKeyDown={e => {
      if (e.key === "Enter" && !e.nativeEvent.isComposing && e.target instanceof HTMLInputElement) e.preventDefault();
    }} onSubmit={e => {
      e.preventDefault();
      if (!locked) save.mutate(lyrics ? picker.patch : tags);
    }}>
      <fieldset disabled={busy} aria-busy={busy}>
        <header className="edit-bar">
          {navigation}
          <div className="edit-actions">
            {undo && <button type="button" className="button" onClick={() => save.mutate(undefined)}><RotateCcw size={14} />撤销写入</button>}
            {(!undo || pending) && <button type="button" className="button" disabled={!pending && !selected && !draft.lyric}
              onClick={restore}>还原</button>}
            <button type="submit" className="button primary" disabled={locked}>
              <Check size={16} />{busy ? "处理中…" : "保存并替换"}<kbd>{/Mac/.test(navigator.platform) ? "⌘ S" : "Ctrl S"}</kbd>
            </button>
          </div>
        </header>
        {save.error ? <p className="editor-status error" role="alert">{String(save.error)}</p> :
          !busy && notice && (notice.page ?? "标签") === page && <p className={"editor-status " + (notice.warn ? "warn" : "success")} role="status">{notice.text}</p>}
        <div className="edit-scroll" key={page} ref={scroll}>
          {lyrics ? <LyricPicker picker={picker} track={track} rows={rows} values={values} coverUrl={preview} audio={audio}
            original={original} change={lyric => change({ lyric })} /> :
          <div className="edit-body">
            <section className="tag-overview">
              <div className="cover-choice">
                <button type="button" title="封面预览" disabled={!preview} onClick={() => setModal("封面预览")}>
                  <Cover track={{ title: values.title, coverUrl: preview }} />
                </button>
                <label><input type="checkbox" checked={!!coverUrl} disabled={!artwork || !canCover(artwork)}
                  onChange={e => change({ cover: e.target.checked })} />同步替换封面</label>
                {covers.length > 1 && <select aria-label="封面来源" value={draft.artwork?.id ?? ""}
                  onChange={e => change({ artwork: covers.find(c => c.id === e.target.value), cover: true })}>
                  <option value="">跟随匹配封面</option>
                  {covers.map(c => <option key={c.id} value={c.id}>{sourceName(c.provider)} · {c.album} {c.year || ""}</option>)}
                </select>}
              </div>
              <div className="tag-inputs">
                <div className="file-line">
                  <h1 title={original.path}>{fileName(original.path) || original.title}</h1>
                  <IconButton title="文件信息" onClick={() => setModal("文件信息")}><Info size={15} /></IconButton>
                  <small>{audio}</small>
                  <button type="button" className="button" disabled={!count} onClick={() => setModal("标签改动")}>
                    <Columns2 size={15} />{count ? "对比 " + count + " 项改动" : "暂无改动"}
                  </button>
                </div>
                <div className="tag-grid">
                  {tagKeys.map(key => {
                    const numeric = ["year", "trackNo", "discNo"].includes(key);
                    const modified = changes.includes(key);
                    const checkArtist = key === "artist" && artistReview && !artistEdited;
                    const proposed = candidate?.fields.find(f => f.key === key)?.proposed;
                    return <div key={key} className={"tag-input " + key + (modified ? " modified" : "")}>
                      <label htmlFor={"tag-" + key}>{tagLabels[key]}</label>
                      <input id={"tag-" + key} value={values[key]} placeholder="未填写" inputMode={numeric ? "numeric" : "text"}
                        aria-describedby={checkArtist ? "artist-review" : undefined}
                        pattern={numeric ? "[1-9][0-9]{0,3}" : undefined} title={numeric ? "请输入 1 至 9999 的整数" : values[key]}
                        onChange={e => edit(key, e.target.value)} />
                      {modified && <IconButton title={"恢复" + tagLabels[key] + " · " + (before[key] || "未填写")}
                        onClick={() => edit(key, before[key])}><RotateCcw size={14} /></IconButton>}
                      {checkArtist && <small id="artist-review" className="warn" role="status">
                        <TriangleAlert size={13} aria-hidden="true" />歌手待核对
                      </small>}
                      {proposed && proposed !== values[key] && <button type="button" className="proposal"
                        onClick={() => edit(key, proposed)}>采用 {proposed}</button>}
                    </div>;
                  })}
                </div>
              </div>
            </section>
            <section className="matches">
              <div className="matches-head">
                <h2>匹配结果 <small>{choices.length}</small></h2>
                <label><input type="checkbox" checked={overwrite} onChange={e => change({ overwrite: e.target.checked, policyChosen: true, candidate: selected })} />替换已有字段</label>
                <div className="match-tools">
                  <select aria-label="标签来源" value={source} onChange={e => selectSource(e.target.value)}>
                    <option value="">全部来源</option>
                    {providers.map(s => <option key={s.id} value={s.id}>
                      {sourceName(s.id)}{!s.enabled ? "（未启用）" : candidates.data ? " · " + options.filter(c => c.provider === s.id).length : ""}
                    </option>)}
                  </select>
                  <button type="button" className="button secondary" title="按当前标签重新匹配"
                    disabled={!values.title.trim() || candidates.isFetching || !sources.length} onClick={search}>
                    <RefreshCw size={15} className={candidates.isFetching ? "spin" : ""} />
                    {candidates.isFetching ? "匹配中…" : "重新匹配"}
                  </button>
                </div>
              </div>
              {!!release.error && <p className="warn">{String(release.error)}</p>}
              {release.isFetching && <p>正在核对发行版曲序…</p>}
              {candidate?.review && !artistReview && <p className="warn">{candidate.review}，请核对后写入。</p>}
              {candidates.data?.warnings?.map(msg => <p className="warn" key={msg}>{msg}</p>)}
              {candidates.error ? <p className="warn">{String(candidates.error)}，可继续手动填写。</p> :
                !sources.length ? <p>请在来源菜单中启用标签来源。</p> : !lookup.title ? <p>填写标题后可重新匹配。</p> :
                !ready || candidates.isLoading ? <p role="status">正在匹配…</p> :
                !choices.length && <p>{options.length ? "该来源没有匹配版本，可切换到全部来源。" : "未匹配到标签，可修改标题或艺术家后重试。"}</p>}
              {!!choices.length && <div className="match-columns"><span /><span>标题</span><span>艺术家</span><span>专辑</span>
                <span>年份</span><span>时长</span><span>来源</span><span>匹配度 <ArrowDown size={13} /></span></div>}
              {choices.map(c => <button key={c.id} type="button" className="match-row" aria-pressed={c.id === selected?.id}
                onClick={() => {
                  change({ candidate: c, artwork: undefined, overwrite: draft.policyChosen ? overwrite : true });
                  scroll.current?.scrollTo(0, 0);
                }}>
                <span className="match-check"><Check size={12} /></span>
                <strong><Cover track={{ title: c.title, coverUrl: c.previewUrl || c.coverUrl }} />{c.title}</strong>
                <span>{c.artist}</span><span>{c.album || "未知专辑"}</span><span>{c.year || "未填写"}</span>
                <span>{c.duration ? formatTime(c.duration) : "未知"}</span><span>{sourceName(c.provider)}</span>
                <b>{Math.round(c.score * 100)}%</b>
              </button>)}
            </section>
          </div>}
        </div>
      </fieldset>
    </form>
    {enableId && <Modal title={"启用" + sourceName(enableId) + "？"} busy={enableSource.isPending} close={() => setEnableId("")}>
      <p>{isPreview ? "浏览器仅使用离线示例，刷新后恢复默认设置。" :
        "启用后会向该服务发送曲名、艺术家和专辑等信息以查询匹配结果。可在设置的「标签来源」中关闭。"}</p>
      {enableId === "netease" && <p>网易云音乐为实验性来源，同时提供标签、封面和歌词。</p>}
      {enableSource.error && <p className="error" role="alert">{String(enableSource.error)}</p>}
      <div className="dialog-actions">
        <button type="button" className="button secondary" disabled={enableSource.isPending} onClick={() => setEnableId("")}>取消</button>
        <button type="button" className="button primary" disabled={enableSource.isPending}
          onClick={() => enableSource.mutate(enableId)}>{enableSource.isPending ? "启用中…" : "启用并匹配"}</button>
      </div>
    </Modal>}
    {modal && <Modal title={modal} close={() => setModal(undefined)}>
      {modal === "标签改动" ? <dl className="facts">
        {changes.map(k => <div key={k}><dt>{tagLabels[k]}</dt><dd>{before[k] || "未填写"} → {tags.fields[k] || "清空"}</dd></div>)}
        {coverUrl && <div><dt>封面</dt><dd>{original.hasCover ? "替换内嵌封面" : "新增内嵌封面"}</dd></div>}
      </dl> : modal === "封面预览" ? <img className="cover-large" alt="封面" src={preview} /> :
        <dl className="facts">{Object.entries({ 文件名: fileName(original.path), 格式: track.format, 大小: formatBytes(track.size),
          时长: formatTime(original.duration || track.duration), 采样率: track.sampleRate ? track.sampleRate + " Hz" : "未知",
          比特率: track.bitrate ? track.bitrate + " kbps" : "未知", 路径: original.path }).map(([k,v]) =>
          <div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>}
    </Modal>}
  </>;
}
