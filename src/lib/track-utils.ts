import type { Track, TagCandidate, TagPatch } from "../mygo";

export type SortKey = "default" | "title" | "artist" | "album" | "duration" | "year" | "format";
export function filterTracks(tracks: Track[], search: string, format: string, sort: SortKey, descending: boolean) {
  const needle = search.trim().toLocaleLowerCase();
  return tracks.filter(t =>
    (!needle || [t.title, t.artist, t.album, t.path].join(" ").toLocaleLowerCase().includes(needle)) &&
    (format === "all" || t.format === format)
  ).sort((a, b) => {
    if (sort === "default") return 0;
    const av = a[sort], bv = b[sort];
    const diff = typeof av === "number" && typeof bv === "number" ? av - bv : String(av).localeCompare(String(bv), "zh-CN");
    return (diff || a.id.localeCompare(b.id)) * (descending ? -1 : 1);
  });
}
export function albumGroups(tracks: Track[], artists = false) {
  const groups = new Map<string, Track[]>();
  for (const track of tracks) {
    const key = artists ? track.artist || "未知艺术家" : JSON.stringify([track.album || "未整理", track.albumArtist || track.artist]);
    const group = groups.get(key) ?? [];
    group.push(track);
    groups.set(key, group);
  }
  return [...groups.entries()].map(([id, rows]) => ({
    id, rows, name: artists ? rows[0]!.artist || "未知艺术家" : rows[0]!.album || "未整理",
    subtitle: artists ? new Set(rows.map(t => t.album).filter(Boolean)).size + " 张专辑" : rows[0]!.albumArtist || rows[0]!.artist || "未知艺术家",
  }));
}
export function candidatePatch(trackId: string, candidate: TagCandidate, checked: Set<string>, overwrite: boolean, cover: boolean): TagPatch {
  return {
    trackId, fields: Object.fromEntries(candidate.fields.filter(f =>
      checked.has(f.key) && f.proposed && f.current !== f.proposed && (overwrite || !f.current)
    ).map(f => [f.key, f.proposed])),
    overwrite, coverUrl: cover ? candidate.coverUrl : "", rewriteCover: false, lyrics: "", writeSidecar: false, sidecarOnly: false, replaceSidecar: false,
  };
}

export function batchCoverPatch(candidate: TagCandidate | undefined, hasCover: boolean, enabled: string[], withCover: boolean): Pick<TagPatch, "coverUrl" | "rewriteCover"> {
  const allowed = candidate && enabled.includes(candidate.provider) &&
    (candidate.provider !== "musicbrainz" || enabled.includes("coverart"));
  const coverUrl = withCover && allowed ? candidate.coverUrl : "";
  return { coverUrl, rewriteCover: withCover && (!!coverUrl || hasCover) };
}
export function audioPlayable(format: string) {
  return ["MP3", "FLAC", "M4A", "MP4", "OGG", "WAV"].includes(format.toUpperCase());
}

export const tagLabels = {
  title: "标题", artist: "艺术家", album: "专辑", albumArtist: "专辑艺术家",
  genre: "流派", year: "年份", trackNo: "音轨号", discNo: "碟号", comment: "注释",
};
export type TagKey = keyof typeof tagLabels;
export const tagKeys = Object.keys(tagLabels) as TagKey[];
export const nameFields = tagKeys.filter(key => key !== "comment");
export function fileName(path: string) { return path.split(/[/\\]/).pop() || ""; }

export function renamePlan(track: Track, template: string) {
  const name = fileName(track.path);
  const extension = name.slice(name.lastIndexOf("."));
  let error = "";
  if (track.status === "missing" || !track.path || !extension.startsWith(".")) error = "没有本地文件";
  if (/[{}]/.test(template.replace(/\{[^{}]+\}/g, ""))) error = "模板括号不完整";
  const stem = template.replace(/\{([^{}]+)\}/g, (_, label: string) => {
    const key = nameFields.find(k => tagLabels[k] === label);
    if (!key) { error = "未知字段 " + label; return ""; }
    const value = track[key];
    if (!value || (key === "album" && value === "未整理")) { error = "缺少" + label; return ""; }
    return String(value).replace(/[\\/:*?"<>|\x00-\x1f]/g, "_");
  }).trim();
  if (!error && (!stem || /^\.|\.$|[\\/:*?"<>|\x00-\x1f]/.test(stem))) error = "文件名为空或含有无效字符";
  const next = stem + extension;
  if (!error && next === name) error = "文件名未变化";
  return { track, name, next, stem, error };
}

export function bestMatch(t: Track, candidates: TagCandidate[], threshold: number, preview: boolean) {
  const same = (a: string, b: string) => a.trim().toLocaleLowerCase() === b.trim().toLocaleLowerCase();
  return candidates.filter(c => (preview || c.provider !== "mock") && !c.review && c.score >= threshold &&
    same(c.title, t.title) && (!t.artist || same(c.artist, t.artist)))
    .sort((a, b) => b.score - a.score)[0];
}

export function timedLyrics(text: string) {
  return text.split("\n").some(line => {
    const tags = line.trimStart().match(/^(?:\[\d+:[0-5]\d(?:[.:]\d{1,3})?\])+/)?.[0];
    return !!tags && /[1-9]/.test(tags);
  });
}

export function sourceName(id: string) {
  return ({ musicbrainz: "MusicBrainz", lrclib: "LRCLIB", netease: "网易云", mock: "示例" } as Record<string, string>)[id] || id;
}
