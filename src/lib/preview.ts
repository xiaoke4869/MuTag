import type {
  AppSettings, Highlight, DownloadEvent, DownloadJob, MusicPage, MusicResult, LibraryEvent, PlayerState, ScanEvent,
  ScanRoot, LyricSearch, TagSearch, TagCandidate, TagPatch, TagSet, Track, TrackQuery,
} from "../mygo";

// Fictional releases, only for the standalone browser.
function song(id: string, title: string, artist: string, album: string, genre: string,
  year: number, duration: number, format = "FLAC", trackNo = 1): Track {
  const bitrate = format === "MP3" ? 320 : format === "M4A" ? 256 : format === "WAV" ? 1411 : 982;
  return {
    id: "preview-" + id + trackNo, title, artist, album, genre, year, duration, format,
    albumArtist: artist, discNo: 1, trackNo, bitrate, sampleRate: 44100, size: bitrate * 125 * duration,
    path: "/Music/" + artist + "/" + title + "." + format.toLowerCase(),
    coverUrl: "", matchScore: 0, updatedAt: new Date().toISOString(),
    status: !year || !genre || !album ? "untagged" : "ok",
  };
}

// Local fixtures for the browser player, separate from online search results.
const sunset = [
  "天色慢慢落在海面", "最后一班车驶过长街", "风把衬衫吹成了帆", "我们沿着暮色走远",
  "你说等到星光浮现", "就把今天寄给明天", "让余晖停在你肩上", "让海浪把脚印收藏",
  "一盏灯亮起在远方", "一座城慢慢地靠岸", "我听见潮汐的回响", "漫过了安静的车站",
  "晚风还在轻轻地唱", "把夜色折成一封信", "那行没写完的地址", "是你回头看的方向",
];
function demoLyrics(lines: string[], duration: number) {
  return Array.from({ length: Math.ceil(duration / 5) }, (_, i) => {
    const seconds = i * 5;
    return "[" + Math.floor(seconds / 60) + ":" + String(seconds % 60).padStart(2, "0") + "]" + lines[i % lines.length];
  }).join("\n");
}
const initial: PreviewTrack[] = [
  { ...song("afterglow", "Afterglow", "Luca Marin", "Afterglow", "Electronic", 2024, 262, "FLAC", 3), lyrics: demoLyrics(sunset, 262) },
  { ...song("tidal", "Ocean Breeze", "Noah Reed", "Tidal", "Ambient", 2023, 218, "MP3"),
    sidecar: demoLyrics(["潮水穿过寂静的港湾", "月光漂向海的另一端", "遥远的灯塔转了一圈", "蓝色的梦又回到身边"], 218) },
  song("mist", "远山", "林屿", "山谷来信", "", 0, 286),
  song("phase", "Phase Shift", "Echo District", "Phase", "Synthwave", 2025, 235, "M4A"),
  song("moss", "In the Woods", "The Pines", "Moss", "Indie Folk", 2022, 322),
  song("city", "夏夜晚风", "霓虹电台", "城市漫游", "City Pop", 0, 241, "MP3"),
  song("petals", "Bloom", "Elena Rose", "Petals", "Dream Pop", 2024, 198),
  song("waveform", "Static", "Parallel Lines", "Waveform", "Techno", 2023, 264, "WAV"),
  song("metropolis", "Night Train", "Modern Theory", "Metropolis", "", 0, 213),
  song("mirage", "Desert Sun", "Atlas North", "Mirage", "Ambient", 2021, 302, "M4A"),
  song("tidal", "Low Tide", "Noah Reed", "Tidal", "Ambient", 2023, 191, "MP3", 2),
  song("afterglow", "Last Light", "Luca Marin", "Afterglow", "Electronic", 2024, 215, "FLAC", 5),
];
let tracks = initial;
// Browser highlights persist locally; desktop highlights live in SQLite.
const highlights = new Map<string, Highlight>();
try {
 const stored: unknown = JSON.parse(localStorage.getItem("mutag-highlights") || "[]");
 if (Array.isArray(stored)) for (const h of stored) {
  const t = tracks.find(t => t.id === h?.trackId);
  if (t && Number.isFinite(h.start) && Number.isFinite(h.end) && h.start >= 0 && h.end > h.start && h.end <= t.duration) highlights.set(h.trackId, { trackId:h.trackId,start:h.start,end:h.end });
 }
} catch { /* Local storage can be unavailable. */ }
function persistHighlights() { try { localStorage.setItem("mutag-highlights", JSON.stringify([...highlights.values()])); } catch { /* Session only. */ } }
let savedPlayHighlights = true;
try { savedPlayHighlights = localStorage.getItem("mutag-play-highlights") !== "false"; } catch { /* Session only. */ }
let settings: AppSettings = {
 playHighlights: savedPlayHighlights,
  menuBar: { enabled: false, keepRunning: false, mode: "both", width: 200, scrollLong: false, fade: true, animation: "fade",
    translation: false, hidePaused: false, titleOnly: false },
  providers: [
    { id: "musicbrainz", name: "MusicBrainz", enabled: true, apiKey: "", baseUrl: "https://musicbrainz.org/ws/2" },
    { id: "coverart", name: "Cover Art Archive", enabled: true, apiKey: "", baseUrl: "https://coverartarchive.org" },
    { id: "netease", name: "网易云音乐（实验）", enabled: false, apiKey: "", baseUrl: "https://music.163.com/api" },
    { id: "lrclib", name: "LRCLIB", enabled: true, apiKey: "", baseUrl: "https://lrclib.net/api" },
  ],
  writePolicy: "fill-empty", id3Version: "2.3", coverMaxSize: 1200,
  writeLrc: true, concurrency: 4, downloadDir: "~/Download", autoApplyScore: 0.92,
};
function event<T>() {
  const listeners = new Set<(data: T) => void>();
  return {
    on(fn: (data: T) => void) { listeners.add(fn); return () => { listeners.delete(fn); }; },
    emit(data: T) { listeners.forEach(fn => fn(data)); },
  };
}
export const events = {
  player: event<PlayerState>(), scan: event<ScanEvent>(), download: event<DownloadEvent>(), library: event<LibraryEvent>(),
};
function track(id: string): PreviewTrack {
  const found = tracks.find(t => t.id === id);
  if (!found) throw new Error("曲目不存在，请重新选择");
  return found;
}
export const LibraryService = {
  async listTracks(q: TrackQuery) { return tracks.slice(q.offset, q.offset + q.limit); },
  async removeTracks(ids: string[]) {
    const removed = new Set(ids);
    tracks = tracks.filter(t => !removed.has(t.id));
    for (const id of removed) highlights.delete(id);
    persistHighlights();
    queue = queue.filter(id => !removed.has(id));
    if (removed.has(state.trackId)) {
      stopSource();
      state = { ...initialPlayer, volume: state.volume };
      notify();
    }
  },
  async clearTracks() {
    stopSource();
    tracks = [];
    highlights.clear();
    persistHighlights();
    queue = [];
    snapshots.clear();
    state = { ...initialPlayer, volume: state.volume };
    notify();
  },
};

// A quiet synthesized arpeggio lets play, seek, mute and queue controls work
// offline. It only starts in response to a play gesture.
let queue: string[] = [];
let mode: "order" | "repeat" | "shuffle" | "single" = "order";
let shuffleRemaining: number[] = [];
const initialPlayer: PlayerState = {
  trackId: "", title: "", artist: "", album: "", coverUrl: "", status: "stopped",
  highlight: null, position: 0, duration: 0, volume: 0.8, queueIndex: 0, queueLength: 0, mode: "order",
};
let state = { ...initialPlayer };
let audio: AudioContext | undefined;
let gain: GainNode | undefined;
let source: AudioBufferSourceNode | undefined;
let start = 0;
let soundGeneration = 0;
function stopSource() {
 soundGeneration++;
 if (source) { source.onended=null; source.stop(); source=undefined; }
}
function bounds() { return settings.playHighlights && state.highlight ? state.highlight : { start:0, end:state.duration }; }
function constrain(position: number) {
 const range=bounds();
 return position < range.start || position >= range.end ? range.start : position;
}
async function applyRange() {
 state.highlight = highlights.get(state.trackId) || null;
 const position = constrain(state.status === "playing" && audio ? audio.currentTime-start : state.position);
 if (state.status === "playing") await sound(position);
 else { state.position=position; notify(); }
}


function notify() { events.player.emit({ ...state }); }
function resetShuffle(includeCurrent = false) {
  shuffleRemaining = queue.map((_, i) => i).filter(i => includeCurrent || i !== state.queueIndex);
  for (let i = shuffleRemaining.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [shuffleRemaining[i], shuffleRemaining[j]] = [shuffleRemaining[j]!, shuffleRemaining[i]!];
  }
}
async function sound(position: number) {
  stopSource();
  const generation=soundGeneration;
  audio ??= new AudioContext();
  await audio.resume();
  if (generation !== soundGeneration) return;
  position=constrain(position);
  if (!gain) {
    gain = audio.createGain();
    gain.connect(audio.destination);
  }
  gain.gain.value = state.volume;
  const length = audio.sampleRate * 4;
  const buffer = audio.createBuffer(1, length, audio.sampleRate);
  const values = buffer.getChannelData(0);
  const base = 196 * 2 ** (tracks.findIndex(t => t.id === state.trackId) / 12);
  for (const [index, ratio] of [1, 1.5, 2, 2.5, 1.333, 2, 2.667, 2].entries()) {
    for (let i = 0; i < length / 2; i++) {
      const time = i / audio.sampleRate;
      const envelope = Math.min(time * 30, 1) * Math.exp(-time * 3);
      values[(index * length / 8 + i) % length]! += 0.09 * Math.sin(time * base * ratio * 2 * Math.PI) * envelope;
    }
  }
  source = audio.createBufferSource();
  source.buffer = buffer;
  source.loop = true;
  source.connect(gain);
  const active=source;
  source.onended=() => {
   if (source!==active || state.status!=="playing") return;
   source=undefined;
   void (mode==="single" ? play(state.trackId) : PlayerService.next());
  };
  source.start(0, position % 4);
  source.stop(audio.currentTime + Math.max(0, bounds().end-position));
  start = audio.currentTime - position;
  state = { ...state, position, status: "playing" };
  notify();
}
async function play(id: string) {
  const t = track(id);
  state = {
    ...state, trackId: id, title: t.title, artist: t.artist, album: t.album, coverUrl: t.coverUrl,
    duration: t.duration, queueIndex: queue.indexOf(id), queueLength: queue.length,
    mode, highlight: highlights.get(id) || null,
  };
  await sound(0);
  return { ...state };
}
export const PlayerService = {
  async saveHighlight(trackId: string, start: number, end: number) {
    if (state.trackId !== trackId || !["playing", "paused"].includes(state.status)) throw new Error("歌曲已切换，请重新选择高光片段");
    if (!Number.isFinite(start) || !Number.isFinite(end) || start < 0 || end <= start || end > state.duration) throw new Error("无效的高光片段");
    highlights.set(trackId, { trackId, start, end }); persistHighlights();
    if (settings.playHighlights) await applyRange();
    else { state.highlight={ trackId,start,end }; notify(); }
  },
  async removeHighlight(trackId: string) {
    highlights.delete(trackId); persistHighlights();
    if (state.trackId === trackId) {
      if (settings.playHighlights && state.highlight) await applyRange();
      else { state.highlight=null; notify(); }
    }
  },
  async state() {
    if (state.status === "playing" && audio) {
      state.position = audio.currentTime - start;
      state.position = Math.min(state.position, bounds().end);
    }
    return { ...state };
  },
  async setQueue(ids: string[], index: number) {
    queue = ids;
    state = { ...state, queueIndex: index, queueLength: ids.length };
    resetShuffle();
  },
  async setMode(next: string) {
    if (!["order", "repeat", "shuffle", "single"].includes(next)) throw new Error("无效的播放模式");
    mode = next as typeof mode;
    state = { ...state, mode };
    resetShuffle();
    notify();
  },
  play,
  async toggle() {
    if (!state.trackId && queue.length) return play(queue[state.queueIndex] || queue[0]!);
    if (state.status === "playing") {
      stopSource();
      state.position = audio!.currentTime - start;
      state.status = "paused";
      notify();
    } else if (state.status === "stopped" && mode === "shuffle" && queue.length) {
      resetShuffle(true);
      const index = shuffleRemaining.shift()!;
      return play(queue[index]!);
    } else await sound(state.position);
  },
  async next() {
    if (!queue.length) throw new Error("队列为空");
    if (mode === "shuffle") {
      if (queue.length === 1) {
        stopSource();
        state = { ...state, status: "stopped", position: 0 };
        notify();
        return { ...state };
      }
      if (!shuffleRemaining.length) {
        stopSource();
        state = { ...state, status: "stopped", position: 0 };
        notify();
        return { ...state };
      }
      const index = shuffleRemaining.shift()!;
      return play(queue[index]!);
    }
    if (state.queueIndex + 1 >= queue.length) {
      if (mode !== "repeat") {
        stopSource();
        state = { ...state, status: "stopped", position: 0 };
        notify();
        return { ...state };
      }
      return play(queue[0]!);
    }
    return play(queue[state.queueIndex + 1]!);
  },
  async prev() { return play(queue[(state.queueIndex - 1 + queue.length) % queue.length]!); },
  async seek(position: number) {
    if (!Number.isFinite(position)) throw new Error("无效的播放位置");
    const range = bounds();
    position = Math.max(range.start, Math.min(position, Math.max(range.start,range.end - 0.001)));
    if (state.status === "playing") await sound(position);
    else { state.position = position; notify(); }
  },
  async setVolume(volume: number) { state.volume = volume; if (gain) gain.gain.value = volume; notify(); },
};

type PreviewTrack = Track & { comment?: string; lyrics?: string; sidecar?: string };
const snapshots = new Map<string, PreviewTrack>();
const labels = { title: "标题", artist: "艺术家", album: "专辑", albumArtist: "专辑艺术家", genre: "流派", year: "年份", trackNo: "音轨号", discNo: "碟号" };
export const TagsService = {
  async playbackText(id: string) {
    const t = track(id);
    return { embedded: t.lyrics || "", sidecar: t.sidecar || "", source: "" };
  },
  async cover(id: string) {
    const { album, coverUrl } = track(id);
    if (coverUrl) return coverUrl;
    return album === "Afterglow" ? "/afterglow.jpg" : album === "Tidal" ? "/tidal.jpg" : "";
  },
  async read(id: string): Promise<TagSet> {
    const t = track(id);
    return { ...t, hasCover: !!t.coverUrl, comment: t.comment ?? "", embedded: t.lyrics || "", sidecar: t.sidecar || "", hasSidecar: !!t.sidecar, lyrics: t.lyrics || t.sidecar || "" };
  },
  async lyrics(title: string, artist: string, _album: string) {
    if (!settings.providers.find(p => p.id === "lrclib")?.enabled) throw new Error("请在设置中启用 LRCLIB");
    return sampleLyrics(title, artist);
  },
  async searchLyrics(id: string, title: string, artist: string, album: string, source: string): Promise<LyricSearch> {
    const t = track(id);
    const providers = settings.providers.filter(p => p.enabled && ["lrclib","netease"].includes(p.id) && (!source || p.id === source));
    const text = await sampleLyrics(title, artist);
    return { warnings: [], items: providers.flatMap(p => [0,1].map(i => ({
      id: p.id + ":" + i, provider: p.id, score: i ? 0.70 : 1, title, artist, album: i ? album + " (Live)" : album, duration: t.duration + i*29,
      text: i ? text.replace("前奏", "现场版前奏") : text, synced: true, instrumental: false, review: i ? "时长相差 29 秒" : "",
    }))) };
  },
  async fetchLyrics(_id: string) { return ""; },
  async release(id: string, title: string, artist: string, album: string, candidateId: string) {
    const row = (await TagsService.searchTags(id, title, artist, album, "musicbrainz")).items.find(c => c.id === candidateId);
    if (!row) throw Error("未找到示例发行版");
    return row;
  },
  async searchTags(id: string, title: string, artist: string, _album: string, source: string): Promise<TagSearch> {
    const providers = settings.providers.filter(p => p.enabled && ["musicbrainz","netease"].includes(p.id) && (!source || p.id === source));
    if (!providers.length) return { warnings: [], items: [] };
    const items = await TagsService.candidates(id, title, artist);
    const coverUrl = await TagsService.cover(id);
    return { warnings: [], items: providers.flatMap(p => items.map(c => ({ ...c, coverUrl, id: p.id + c.id, provider: p.id }))) };
  },
  async rename(id: string, stem: string) {
    const t = track(id);
    const path = t.path.slice(0, t.path.lastIndexOf("/") + 1) + stem + t.path.slice(t.path.lastIndexOf("."));
    if (tracks.some(item => item.id !== id && item.path === path)) throw new Error("文件已存在");
    tracks = tracks.map(item => item.id === id ? { ...item, path } : item);
    return path;
  },
  async candidates(id: string, title?: string, artist?: string): Promise<TagCandidate[]> {
    if (!settings.providers.some(p => p.enabled && ["musicbrainz","netease"].includes(p.id))) throw new Error("请先启用标签来源");
    const t = track(id);
    return ["", " (Live)"].map((suffix, i) => {
      const values = { ...t, title: (title || t.title) + suffix, artist: artist ?? t.artist, genre: t.genre || "Ambient", year: i ? 2025 : t.year || 2023 };
      const score = i ? 0.72 : 0.96;
      return {
        ...values, duration: t.duration + i*29, review: i ? "现场版" : "", recordingId: String(i), releaseId: String(i), previewUrl: "", id: "sample-" + i, provider: "mock", score, lyrics: "", coverUrl: "",
        fields: (Object.keys(labels) as (keyof typeof labels)[]).map(key => ({
          key, label: labels[key], current: String(t[key] || ""), proposed: String(values[key]), source: "mock", confidence: score,
        })),
      };
    });
  },
  async apply(patch: TagPatch) {
    const t = track(patch.trackId);
    snapshots.set(t.id, t);
    const next = {
      ...t,
      coverUrl: patch.coverUrl && (patch.overwrite || patch.rewriteCover || !t.coverUrl) ? patch.coverUrl : t.coverUrl,
      lyrics: patch.sidecarOnly ? t.lyrics : patch.lyrics || t.lyrics,
      sidecar: patch.writeSidecar ? patch.lyrics : t.sidecar,
    };
    for (const [key, value] of Object.entries(patch.fields)) {
      if (!patch.overwrite && t[key as keyof Track]) continue;
      Object.assign(next, { [key]: typeof t[key as keyof Track] === "number" ? Number(value) : value });
    }
    next.status = next.artist && next.album && next.genre && next.year ? "ok" : "untagged";
    tracks = tracks.map(row => row.id === t.id ? next : row);
    return "";
  },
  async undo(id: string) {
    const previous = snapshots.get(id);
    if (!previous) throw new Error("本次会话中没有可撤销的修改");
    tracks = tracks.map(t => t.id === id ? { ...previous, path: t.path } : t);
    snapshots.delete(id);
  },
};
export const ScanService = {
  async listRoots(): Promise<ScanRoot[]> { return []; },
  async addRoot(_path: string): Promise<ScanRoot> { throw new Error("请在桌面应用中添加音乐文件夹。"); },
  async start(_id: string) { throw new Error("请在桌面应用中扫描本地文件。"); },
  async cancel(_id: string) { throw new Error("没有正在进行的扫描。"); },
};
export const DownloadService = {
  async search(keyword: string, page: number): Promise<MusicPage> {
    const matches = initial.filter(t => [t.title, t.artist, t.album].join(" ").toLowerCase().includes(keyword.toLowerCase()));
    const songs = matches.slice((page - 1) * 5, page * 5).map(t => ({
      id: t.id, title: t.title, artist: t.artist, album: t.album, duration: t.duration, coverUrl: "",
      quality: t.format === "FLAC" ? "FLAC" : "MP3 320K",
    }));
    return { songs, total: matches.length, hasMore: page * 5 < matches.length };
  },
  async addSong(_song: MusicResult): Promise<DownloadJob> { throw new Error("请在桌面应用中下载歌曲。"); },
  async list(): Promise<DownloadJob[]> { return []; },
  async add(_url: string): Promise<DownloadJob> { throw new Error("请在桌面应用中使用直链下载。"); },
  async cancel(_id: string) { throw new Error("没有正在进行的下载。"); },
};
export const SettingsService = {
  async get() { return structuredClone(settings); },
  async save(next: AppSettings) {
    const changed=settings.playHighlights!==next.playHighlights;
    settings = structuredClone({ ...next, downloadDir: next.downloadDir.trim() || "~/Download" });
    try { localStorage.setItem("mutag-play-highlights", String(settings.playHighlights)); } catch { /* Session only. */ }
    if (changed && state.highlight) await applyRange();
  },
};
export const SystemService = {
  async info() { return { os: "浏览器", arch: "演示", goVersion: "—", appVersion: "0.1.0", storage: "preview", userData: "当前页面", cache: "—" }; },
};

function sampleLyrics(title: string, artist: string) {
    return ["[ti:" + title + "]", "[ar:" + artist + "]", "[00:00.00]前奏", "[00:12.30]沿着长街，慢慢走远",
      "[00:19.80]树影掠过夜色的边缘", "[00:27.10]风从窗口带来一封信", "[00:34.50]落在琴键之间", "",
      "[00:49.20]远处的灯，一盏一盏", "[00:56.40]点亮了没说完的心愿", "[01:04.00]尾声"].join("\n");
}
