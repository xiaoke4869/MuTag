import { useRef, useState } from "react";
import { Select } from "./Select";
import { refreshWrittenTrack } from "../lib/tag-refresh";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, Check, LoaderCircle } from "lucide-react";
import { Modal, QueryState } from "./UI";
import { isPreview, SettingsService, TagsService, type TagPatch, type Track } from "../lib/services";
import { sourceName, timedLyrics, bestMatch, candidatePatch, batchCoverPatch, nameFields, renamePlan, tagLabels, type TagKey } from "../lib/track-utils";

type Props = { tracks: Track[]; close: () => void };
type Result = { text: string; error?: boolean; patch?: TagPatch; written?: boolean };

export function BatchMatch({ tracks, close }: Props) {
  const client = useQueryClient();
  const settings = useQuery({ queryKey: ["settings"], queryFn: SettingsService.get });
  const [withLyrics, setWithLyrics] = useState(false);
  const [withTags, setWithTags] = useState(true);
  const [withCover, setWithCover] = useState(true);
  const [tagSource, setTagSource] = useState("");
  const [lyricSource, setLyricSource] = useState("");
  const providers = settings.data?.providers.filter(p => p.enabled) || [];
  const threshold = settings.data?.autoApplyScore || 0.92;
  const overwrite = settings.data?.writePolicy === "overwrite";
  const [phase, setPhase] = useState<"start" | "matching" | "review" | "writing" | "done">("start");
  const [results, setResults] = useState<Record<string, Result>>({});
  const [excluded, exclude] = useState(new Set<string>());
  const cancel = useRef(false);
  const busy = phase === "matching" || phase === "writing";
  const selected = tracks.filter(t => results[t.id]?.patch && !excluded.has(t.id));
  function record(id: string, result: Result) {
    setResults(old => ({ ...old, [id]: result }));
  }
  async function scan() {
    cancel.current = false;
    setPhase("matching");
    for (const t of tracks) {
      if (cancel.current) break;
      try {
        if (t.status === "missing") throw new Error("文件缺失");
        const tags = await TagsService.read(t.id);
        const notes: string[] = [], changes: string[] = [];
        const patch: TagPatch = { trackId: t.id, fields: {}, lyrics: "", overwrite, coverUrl: "", rewriteCover: false, writeSidecar: false,
          sidecarOnly: false, replaceSidecar: false };
        let preferred = "";
        if (withTags) {
          const result = await TagsService.searchTags(t.id, tags.title, tags.artist, tags.album, tagSource);
          notes.push(...result.warnings);
          const c = bestMatch({ ...t, ...tags }, result.items, threshold, isPreview);
          if (c) {
            preferred = c.id;
            const fields = c.fields.map(f => {
              const current = String(tags[f.key as TagKey] || "");
              return { ...f, current: f.key === "album" && current === "未整理" ? "" : current };
            });
            patch.fields = candidatePatch(t.id, { ...c, fields }, new Set(fields.map(f => f.key)), overwrite, false).fields;
            for (const f of fields) if (patch.fields[f.key]) changes.push(f.label + " " + (f.current ? f.current + " → " : "") + f.proposed);
          } else notes.push(result.items[0]?.review || "无可信标签");
          Object.assign(patch, batchCoverPatch(c, tags.hasCover, providers.map(p => p.id), withCover));
          if (patch.coverUrl) changes.push(tags.hasCover ? "写入匹配封面，覆盖已有封面" : "新增内嵌封面");
          else if (patch.rewriteCover) changes.push("重新写入现有内嵌封面");
          if (c && changes.length) notes.push(sourceName(c.provider) + " " + Math.round(c.score * 100) + "%");
        }
        if (withLyrics && !tags.embedded && !tags.hasSidecar && !cancel.current) {
          try {
            const result = await TagsService.searchLyrics(t.id, tags.title, tags.artist, tags.album, lyricSource);
            notes.push(...result.warnings);
            const safe = result.items.filter(c => !c.review && !c.instrumental);
            const pick = safe.find(c => c.id === preferred) || (safe.length === 1 ? safe[0] : undefined);
            if (pick) {
              const text = pick.text || await TagsService.fetchLyrics(pick.id);
              if (timedLyrics(text)) {
                patch.lyrics = text;
                patch.writeSidecar = !!settings.data?.writeLrc;
                changes.push(sourceName(pick.provider) + " 内嵌歌词" + (patch.writeSidecar ? "及同名 LRC" : ""));
              } else notes.push("未找到有效时间轴");
            } else notes.push(safe.length ? "多个歌词版本需核对" : "无匹配的同步歌词");
          } catch (e) { notes.push(String(e)); }
        }
        record(t.id, { patch: changes.length ? patch : undefined, text: [...changes, ...notes].join(" · ") || "没有需要写入的字段" });
      } catch (e) { record(t.id, { text: String(e), error: true }); }
    }
    setPhase("review");
  }
  async function write() {
    setPhase("writing");
    cancel.current = false;
    for (const t of selected) {
      if (cancel.current) break;
      try {
        const patch = results[t.id]!.patch!;
        const warning = await TagsService.apply(patch);
        const text = warning || (isPreview ? "示例已更新" : "已写入标签");
        await refreshWrittenTrack(client, t.id, patch, { text, warn: !!warning });
        record(t.id, { text, written: !warning, error: !!warning });
      } catch (e) { record(t.id, { text: String(e), error: true }); }
    }
    await client.invalidateQueries({ queryKey: ["tracks"] });
    setPhase("done");
  }
  return <Modal title={"批量自动匹配 · " + tracks.length + " 首"} close={close} busy={busy} className="batch-dialog">
    <QueryState query={settings}>
      <p>{isPreview ? "浏览器使用示例结果" : "按所选来源逐首查询"}，匹配度至少 {Math.round(threshold * 100)}%。
        {overwrite ? "文字标签允许覆盖，写入前请核对变更。" : "文字标签只补空字段，确认后写入。"}
        {withTags && withCover && "封面会重新写入，即使文字标签未变化。"}</p>
      {phase === "start" && <>
        <label className="check-row"><input type="checkbox" checked={withTags} onChange={e => setWithTags(e.target.checked)} />匹配标签</label>
        {withTags && <label className="check-row"><input type="checkbox" checked={withCover}
          onChange={e => setWithCover(e.target.checked)} />匹配并写入封面，已有封面也重新写入</label>}
        {withTags && <Select label="批量标签来源" value={tagSource} onChange={setTagSource}
          options={[
            { value: "", label: "全部标签来源" },
            ...providers.filter(p => ["musicbrainz", "netease"].includes(p.id)).map(p => ({ value: p.id, label: p.name })),
          ]} />}
        <label className="check-row"><input type="checkbox" checked={withLyrics} onChange={e => setWithLyrics(e.target.checked)} />补全缺失的同步歌词，跳过已有歌词的歌曲</label>
        {withLyrics && <Select label="批量歌词来源" value={lyricSource} onChange={setLyricSource}
          options={[
            { value: "", label: "全部歌词来源" },
            ...providers.filter(p => ["lrclib", "netease"].includes(p.id)).map(p => ({ value: p.id, label: p.name })),
          ]} />}
      </>}
      {phase === "matching" && <progress value={Object.keys(results).length} max={tracks.length} aria-label="匹配进度" />}
      <div className="batch-list">
        {tracks.map(t => {
          const r = results[t.id];
          return <label key={t.id}>
            {phase === "review" && r?.patch && <input type="checkbox" aria-label={"写入 " + t.title}
              checked={!excluded.has(t.id)} onChange={e => {
                const next = new Set(excluded);
                if (e.target.checked) next.delete(t.id); else next.add(t.id);
                exclude(next);
              }} />}
            <span><strong>{t.title}</strong> <small>{t.artist}</small>
              {phase !== "start" && <small className={r?.error ? "warn" : r?.written ? "success" : ""}>
                {phase === "done" && r?.patch ? "未写入" : r?.text || (phase === "matching" ? "等待匹配" : "未匹配")}
              </small>}
            </span>
          </label>;
        })}
      </div>
      <div className="edit-footer">
        {phase === "done" && <small role="status">已完成 {Object.values(results).filter(r => r.written).length} 首，可逐首撤销</small>}
        {busy ? <button className="button secondary" onClick={() => { cancel.current = true; }}>
          <LoaderCircle size={16} className="spin" />当前歌曲完成后停止
        </button> : <button className="button secondary" onClick={close}>关闭</button>}
        {phase === "start" && <button className="button primary" disabled={!withTags && !withLyrics} onClick={scan}>开始匹配</button>}
        {phase === "review" && <button className="button primary" disabled={!selected.length} onClick={write}>
          {overwrite ? "确认覆盖 " : "确认写入 "}{selected.length} 首
        </button>}
      </div>
    </QueryState>
  </Modal>;
}

export function RenameFiles({ tracks, close }: Props) {
  const client = useQueryClient();
  const [template, setTemplate] = useState("{标题}-{艺术家}");
  const [busy, setBusy] = useState(false);
  const [results, setResults] = useState<Record<string, Result>>({});
  const input = useRef<HTMLInputElement>(null);
  const plans = tracks.map(track => renamePlan(track, template));
  const seen = new Map<string, typeof plans[number]>();
  for (const plan of plans) {
    if (plan.error) continue;
    const path = plan.track.path.slice(0, -plan.name.length) + plan.next;
    const other = seen.get(path);
    if (other) other.error = plan.error = "与列表中的新文件名重复";
    seen.set(path, plan);
  }
  const active = plans.filter(p => !p.error && !results[p.track.id]?.written);
  const written = Object.values(results).filter(r => r.written).length;
  async function rename() {
    setBusy(true);
    const next = { ...results };
    for (const { track, stem } of active) {
      try {
        await TagsService.rename(track.id, stem);
        await client.invalidateQueries({ queryKey: ["tagset", track.id] });
        next[track.id] = { text: "已重命名", written: true };
      } catch (e) { next[track.id] = { text: String(e), error: true }; }
    }
    setResults(next);
    await client.invalidateQueries({ queryKey: ["tracks"] });
    setBusy(false);
  }
  return <Modal title="重命名文件" close={close} busy={busy} className="batch-dialog">
    <label className="name-input">文件名模板
      <input ref={input} value={template} disabled={busy || !!written} onChange={e => { setTemplate(e.target.value); setResults({}); }} />
    </label>
    <div className="name-fields">{nameFields.map(k =>
      <button key={k} className="button secondary" disabled={busy || !!written} onClick={() => {
        const el = input.current!;
        el.setRangeText("{" + tagLabels[k] + "}", el.selectionStart!, el.selectionEnd!, "end");
        setTemplate(el.value); setResults({}); el.focus();
      }}>{tagLabels[k]}</button>)}</div>
    <p>保留原目录和扩展名，同步更名同名歌词和封面文件。已有文件不会被覆盖。</p>
    <div className="batch-list">
      {plans.map(({ track, name, next, error }) => <div key={track.id}>
        <span><small>{name}</small>{!error && <strong><ArrowRight size={14} /> {next}</strong>}
          {results[track.id] || error ? <small className={results[track.id]?.written ? "success" : "warn"}>
            {results[track.id]?.text || error}</small> : null}
        </span>
      </div>)}
    </div>
    <div className="edit-footer">
      {!!written && <small className="success" role="status"><Check size={15} /> 已重命名 {written} 首</small>}
      <button className="button secondary" disabled={busy} onClick={close}>关闭</button>
      {written < tracks.length && <button className="button primary" disabled={busy || !active.length}
        onClick={rename}>{busy ? "重命名中…" : "确认重命名 " + active.length + " 首"}</button>}
    </div>
  </Modal>;
}
