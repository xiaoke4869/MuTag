import { useEffect, useMemo, useRef, useState } from "react";
import { Select } from "../components/Select";
import { Link, useSearch } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { SongTable } from "../components/SongTable";
import { useCommand, usePreference } from "../lib/desktop";
import {
  ArrowUpDown, ChevronLeft, Ellipsis, ListFilter, Tags, ListChecks,
  Music2, Plus, SearchX, X,
} from "lucide-react";
import { Cover, IconButton, Modal, QueryState, SearchBox } from "../components/UI";
import { SongMenu, type MenuPosition } from "../components/SongMenu";
import { TrackInfoPopover } from "../components/TrackInfoPopover";
import { clearDrafts, TagEditor, useDrafts } from "../components/TagEditor";
import { BatchMatch, RenameFiles } from "../components/BatchActions";
import { LibraryService, PlayerService, type Track } from "../lib/services";
import { playable, usePlay, useTracks } from "../lib/library";
import { playbackErrorMessage } from "../lib/error-message";
import { albumGroups, filterTracks, type SortKey } from "../lib/track-utils";


const order = { default: "默认顺序", title: "歌曲名", artist: "艺术家", album: "专辑", duration: "时长", year: "年份", format: "格式" };
const defaults = { search: "", format: "all", sort: "default" as SortKey, descending: false };
let last = defaults;

export function LibraryPage() {
  const { view, group } = useSearch({ from: "/" });
  const library = useTracks();
  const [prefs, setPrefs] = useState(last);
  const { search, format, sort, descending } = prefs;
  function update(patch: Partial<typeof prefs>) {
    setPrefs(old => ({ ...old, ...patch }));
  }
  useEffect(() => { last = prefs; }, [prefs]);
  const [selected, setSelected] = useState(new Set<string>());
  const drafts = useDrafts();
  const [checks, setChecks] = useState(false);
  const [cursor, setCursor] = useState("");
  const [editing, setEditing] = useState<{ rows: Track[]; index: number }>();
  const [size, setSize] = usePreference("album-size", 165);
  const anchor = useRef("");
  const [menu, setMenu] = useState<MenuPosition>();
  const [trackInfo, setTrackInfo] = useState<{ track: Track; x: number; y: number }>();
  const [dialog, show] = useState<{ kind: "batch" | "rename"; tracks: Track[] }>();
  const close = () => show(undefined);
  const play = usePlay();
  const playError = play.error ? playbackErrorMessage(play.error) : "";
  const client = useQueryClient();
  const [confirmClear, setConfirmClear] = useState(false);
  const clear = useMutation({
    mutationFn: () => LibraryService.clearTracks(),
    onSuccess: async () => {
      await client.cancelQueries({ queryKey: ["tracks"] });
      client.setQueryData(["tracks"], []);
      client.setQueryData(["queue"], []);
      client.removeQueries({ queryKey: ["tag-result"] });
      void client.invalidateQueries({ queryKey: ["player"] });
      clearDrafts();
      selectAll(false);
      setChecks(false);
      update({ search: "", format: "all" });
      play.reset();
      setConfirmClear(false);
    },
  });
  const remove = useMutation({
    mutationFn: (ids: string[]) => LibraryService.removeTracks(ids),
    onSuccess: async (_, ids) => {
      clearDrafts(ids);
      await client.invalidateQueries({ queryKey: ["tracks"] });
      await client.invalidateQueries({ queryKey: ["player"] });
      setSelected(new Set());
      setCursor("");
      anchor.current = "";
      client.removeQueries({ queryKey: ["tag-result"] });
    },
  });
  const { data: playing } = useQuery({
    queryKey: ["player"], queryFn: PlayerService.state, staleTime: Infinity,
    select: state => state.status === "playing" ? state.trackId : "",
  });
  const all = library.data;
  const collection = useMemo(() => view && group
    ? albumGroups(all ?? [], view === "artists").find(g => g.id === group) : undefined, [all, view, group]);
  const [album, setAlbum] = useState("");
  useEffect(() => { setAlbum(""); }, [view, group]);
  const artistAlbums = useMemo(() => view === "artists" && collection ? albumGroups(collection.rows) : [], [view, collection]);
  const scope = artistAlbums.find(g => g.id === album)?.rows ?? collection?.rows ?? all ?? [];
  const rows = useMemo(() => filterTracks(scope, search, format, sort, descending),
    [scope, search, format, sort, descending]);
  const grouped = view && !group;
  const groups = useMemo(() => grouped ? albumGroups(rows, view === "artists") : [], [grouped, rows, view]);
  const chosen = useMemo(() => rows.filter(t => selected.has(t.id)), [rows, selected]);
  const targets = chosen.length ? chosen : rows;
  const title = collection?.name ?? (view === "albums" ? "专辑" : view === "artists" ? "艺术家" : "全部歌曲");
  useEffect(() => { setSelected(new Set()); setCursor(""); anchor.current = ""; setMenu(undefined); }, [view, group, search, format, album]);

  function selectAll(checked: boolean) {
    anchor.current = checked ? rows[0]?.id ?? "" : "";
    setSelected(new Set(checked ? rows.map(t => t.id) : []));
    setCursor(anchor.current);
  }
  function step(delta: number, range = false) {
    const index = rows.findIndex(t => t.id === cursor);
    const row = rows[index < 0 ? 0 : Math.max(0, Math.min(rows.length - 1, index + delta))];
    if (row) select(row, false, range);
  }
  function openEditor(t = chosen[0] ?? rows.find(row => drafts.has(row.id)) ?? rows[0]) {
    if (!t) return;
    const queue = chosen.length > 1 && selected.has(t.id) ? chosen : rows;
    const index = queue.findIndex(row => row.id === t.id);
    if (index < 0) return;
    if (queue === rows) select(t);
    setEditing({ rows: queue, index });
  }
  useCommand(action => {
    if (grouped || editing) return;
    if (action === "inspector") openEditor();
    if (action === "select-all") selectAll(true);
  });
  function selectRange(start: number, end: number, base?: Set<string>) {
    const lo = Math.max(0, Math.min(start, end));
    const hi = Math.min(rows.length - 1, Math.max(start, end));
    const next = new Set(base);
    for (let i = lo; i <= hi; i++) next.add(rows[i]!.id);
    anchor.current = lo > hi ? "" : rows[start <= end ? lo : hi]!.id;
    setCursor(lo > hi ? "" : rows[start <= end ? hi : lo]!.id);
    setSelected(next);
  }
  function select(t: Track, toggle = false, range = false) {
    const start = range ? rows.findIndex(row => row.id === anchor.current) : -1;
    if (start >= 0) return selectRange(start, rows.indexOf(t));
    setCursor(t.id);
    anchor.current = t.id;
    const next = toggle ? new Set(selected) : new Set<string>();
    if (next.has(t.id)) next.delete(t.id);
    else next.add(t.id);
    setSelected(next);
  }
  function openMenu(e: React.MouseEvent, track?: Track) {
    e.preventDefault();
    e.stopPropagation();
    const button = e.currentTarget as HTMLElement;
    const rect = button.getBoundingClientRect();
    const rightClick = e.type === "contextmenu" && !!(e.clientX || e.clientY);
    if (track && !selected.has(track.id)) select(track);
    setMenu({
      x: rightClick ? e.clientX : track ? rect.right - 206 : rect.left,
      y: rightClick ? e.clientY : rect.bottom + 4,
      track, button,
    });
  }
  function playTrack(t: Track) {
    if (playable(t) && !play.isPending) {
      play.mutate({ rows, id: t.id });
    }
  }
  function toggleSort(next: SortKey) { update({ sort: next, descending: sort === next && !descending }); }
  const formatOptions = [...new Set((all ?? []).map(t => t.format).filter(Boolean))];
  return <div className="library">
    <section className="catalog">
      <header className="catalog-head">
        <div className="catalog-title">
          {group && <Link className="icon-button" aria-label="返回分组" to="/" search={{ view }}><ChevronLeft size={20} /></Link>}
          <h1 title={title}>{title}</h1>
          <span>{grouped ? groups.length + (view === "albums" ? " 张" : " 位") :
            chosen.length > 1 ? "已选 " + chosen.length + " 首" : rows.length + " 首"}</span>
        </div>
        {view === "albums" && grouped && <input className="art-size" type="range" min={120} max={245} value={size} aria-label="封面大小"
          onChange={e => setSize(e.target.valueAsNumber)} />}
        <Link to="/scan" className="icon-button add-music" title="添加音乐" aria-label="添加音乐"><Plus size={17} /></Link>
        {!grouped && <IconButton title={checks ? "退出多选" : "多选歌曲"} aria-pressed={checks}
          onClick={() => setChecks(!checks)}><ListChecks size={17} /></IconButton>}
        <Select label="筛选格式" icon={<ListFilter size={17} />} highlight={format !== "all"} showValue={format !== "all"}
          value={format} onChange={format => update({ format })}
          options={[{ value: "all", label: "全部格式" }, ...formatOptions.map(value => ({ value, label: value }))]} />
        <Select label="排序" icon={<ArrowUpDown size={16} />} highlight={sort !== "default"}
          value={sort + (descending ? "-" : "+")}
          onChange={value => update({ sort: value.slice(0, -1) as SortKey, descending: value.endsWith("-") })}
          options={[
            ...Object.entries(order).map(([key, name]) => ({ value: key + "+", label: name + (key === "default" ? "" : " ↑") })),
            ...Object.entries(order).slice(1).map(([key, name]) => ({ value: key + "-", label: name + " ↓" })),
          ]} />
        {!grouped && <IconButton title={title + "更多操作"} aria-haspopup="menu"
          disabled={!rows.length} onClick={e => openMenu(e)}><Ellipsis size={18} /></IconButton>}
        <SearchBox value={search} change={s => update({ search: s })} />
        {!grouped && <IconButton title="编辑标签" disabled={!rows.length} onClick={() => openEditor()}><Tags size={17} /></IconButton>}
      </header>
      {artistAlbums.length > 1 && <div className="artist-albums" aria-label="艺术家的专辑">
        <button aria-pressed={!album} onClick={() => setAlbum("")}>所有专辑</button>
        {artistAlbums.map(g => <button key={g.id} aria-pressed={album === g.id} onClick={() => setAlbum(g.id)}>
          <Cover track={g.rows[0]} />{g.name}
        </button>)}
      </div>}
      {play.error && <div className="banner error" role="alert">
        {playError.startsWith("文件不存在：") ? playError : `播放失败，${playError}`}
        <IconButton title="关闭提示" onClick={play.reset}><X size={16} /></IconButton></div>}
      {remove.error && <div className="banner error" role="alert">移出列表失败，{String(remove.error)}
        <IconButton title="关闭提示" onClick={() => remove.reset()}><X size={16} /></IconButton></div>}
      <QueryState query={library}>
        {group && !collection ? <div className="empty-state">分组内容已变化<Link className="button secondary" to="/" search={{ view }}>返回分组</Link></div>
        : !rows.length ? <div className="empty-state">
          {all?.length ? <><SearchX size={32} /><strong>没有符合条件的歌曲</strong>
            <button className="button secondary" onClick={() => update(defaults)}>清除筛选</button></>
            : <><Music2 size={32} /><strong>音乐库为空</strong><Link className="button primary" to="/scan">添加音乐目录</Link></>}
        </div> : grouped ? <div style={{ gridTemplateColumns: view === "albums" ? "repeat(auto-fill, minmax(" + size + "px,1fr))" : undefined }} className={"album-grid " + (view === "artists" ? "artists" : "")}>
          {groups.map(g => <Link key={g.id} to="/" search={{ view, group: g.id }} className="album-card">
            <Cover track={g.rows[0]} /><strong>{g.name}</strong><span>{g.subtitle} · {g.rows.length} 首</span>
          </Link>)}
        </div> : <SongTable rows={rows} selected={selected} drafts={drafts} checks={checks} cursor={cursor} step={step}
          playing={playing} pending={play.isPending} sort={sort} descending={descending} toggleSort={toggleSort}
          select={select} selectRange={selectRange} selectAll={selectAll} play={playTrack} menu={openMenu} dismiss={() => setMenu(undefined)} />}
      </QueryState>
    </section>
    {editing && <TagEditor rows={editing.rows} initialIndex={editing.index} close={last => {
      setEditing(undefined);
      if (chosen.length <= 1) select(last);
      document.querySelector<HTMLElement>(".track-scroll")?.focus({ preventScroll: true });
    }} />}
    {menu && <SongMenu position={menu} count={targets.length} close={() => setMenu(undefined)}
      clear={view ? undefined : () => { clear.reset(); setConfirmClear(true); }}
      remove={menu.track || chosen.length ? () => remove.mutate(
        (menu.track && !selected.has(menu.track.id) ? [menu.track] : chosen).map(t => t.id)) : undefined}
      removeCount={menu.track && !selected.has(menu.track.id) ? 1 : chosen.length}
      playing={playing === menu.track?.id} play={playTrack} action={kind => {
        if (kind === "edit") openEditor(menu.track);
        else show({ kind, tracks: targets });
      }} fileInfo={(track, position) => setTrackInfo({ track, ...position })} />}
    {trackInfo && <TrackInfoPopover track={trackInfo.track} position={trackInfo} close={() => setTrackInfo(undefined)} />}
    {confirmClear && <Modal title="清空全部歌曲？" busy={clear.isPending} close={() => setConfirmClear(false)}>
      <p>将从音乐库移除全部 {all?.length} 首歌曲及其高光片段，停止播放并清空播放队列。保留本地文件和扫描目录，重新扫描即可导入歌曲。</p>
      <p>仅保存在曲库中的标签修改和撤销记录会一并清除。</p>
      {!!drafts.size && <p className="warn">{drafts.size} 首歌曲的未写入草稿将丢失。</p>}
      {clear.error && <p role="alert" className="error">{String(clear.error)}</p>}
      <div className="dialog-actions">
        <button className="button secondary" disabled={clear.isPending} onClick={() => setConfirmClear(false)}>取消</button>
        <button className="button primary" disabled={clear.isPending || play.isPending} onClick={() => clear.mutate()}>清空全部歌曲</button>
      </div>
    </Modal>}
    {dialog?.kind === "batch" && <BatchMatch tracks={dialog.tracks} close={close} />}
    {dialog?.kind === "rename" && <RenameFiles tracks={dialog.tracks} close={close} />}
  </div>;
}
