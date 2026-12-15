import { useEffect, useMemo, useRef, useState } from "react";
import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useVirtualizer } from "@tanstack/react-virtual";
import { Download, LoaderCircle, Search } from "lucide-react";
import { DownloadService, isPreview, type MusicResult } from "../lib/services";
import { formatTime } from "../lib/format";
import { Cover } from "./UI";

export function MusicSearch({ queuedSongs }: { queuedSongs: ReadonlySet<string> }) {
  const [input, setInput] = useState("");
  const [keyword, setKeyword] = useState("");
  const [paused, setPaused] = useState(false);
  const client = useQueryClient();
  const search = useInfiniteQuery({
    queryKey: ["music-search", keyword],
    enabled: !!keyword, initialPageParam: 1, staleTime: Infinity, gcTime: 0, retry: false,
    queryFn: ({ pageParam }) => DownloadService.search(keyword, pageParam),
    getNextPageParam: (page, pages) => {
      if (!page.hasMore || !page.songs.length) return undefined;
      // Some providers repeat their final page even when total is higher.
      const repeats = pages.slice(0, -1).some(previous => previous.songs.length === page.songs.length &&
        page.songs.every((song, i) => song.id === previous.songs[i]?.id));
      if (repeats) return undefined;
      return pages.length + 1;
    },
  });
  const { hasNextPage, isFetching, error, fetchNextPage } = search;
  useEffect(() => {
    if (!hasNextPage || isFetching || paused || error) return;
    const timer = setTimeout(() => void fetchNextPage(), 1200);
    return () => clearTimeout(timer);
  }, [hasNextPage, isFetching, paused, error, fetchNextPage, keyword]);

  const songs = useMemo(() => {
    const seen = new Set<string>();
    return (search.data?.pages.flatMap(page => page.songs) ?? []).filter(song => {
      if (seen.has(song.id)) return false;
      seen.add(song.id);
      return true;
    });
  }, [search.data]);
  const total = search.data?.pages[0]?.total ?? 0;
  const add = useMutation({
    mutationFn: (song: MusicResult) => DownloadService.addSong(song),
    onSuccess: () => client.invalidateQueries({ queryKey: ["downloads"] }),
  });
  const scroll = useRef<HTMLDivElement>(null);
  const list = useVirtualizer({
    count: songs.length, getScrollElement: () => scroll.current, estimateSize: () => 58,
    overscan: 4, getItemKey: i => songs[i]!.id,
  });
  useEffect(() => { scroll.current?.scrollTo(0, 0); }, [keyword]);

  return <>
    <form className="inline-form music-form" onSubmit={e => {
      e.preventDefault();
      const next = input.trim();
      if (!next) return;
      setPaused(false);
      add.reset();
      if (keyword === next) void client.resetQueries({ queryKey: ["music-search", keyword] });
      else setKeyword(next);
    }}>
      <input type="search" aria-label="搜索歌曲" placeholder={isPreview ? "搜索示例歌曲，如「远山」" : "输入歌名或歌手"}
        value={input} onChange={e => { setInput(e.target.value); if (!e.target.value.trim()) setKeyword(""); }} />
      <button className="button primary" disabled={!input.trim()}><Search size={16} />搜索</button>
    </form>
    {isPreview && <p>浏览器仅展示示例歌曲，请在桌面版中搜索和下载。</p>}
    {keyword && <div className="section-head results-heading">
      <h2>{search.isLoading ? "正在搜索…" : "搜索结果"}
        <small>{songs.length}{total > songs.length && hasNextPage ? " / " + total : ""}</small>
      </h2>
      {isFetching && <LoaderCircle size={16} className="spin" aria-label="正在加载歌曲" />}
      {error ? <button className="button secondary" onClick={() => search.isFetchNextPageError ? fetchNextPage() : search.refetch()}>重试</button>
        : hasNextPage && <button className="button secondary" onClick={() => setPaused(!paused)}>{paused ? "继续加载" : "暂停加载"}</button>}
    </div>}
    {error && <p role="alert" className="error">{String(error)}</p>}
    {add.error && <p role="alert" className="error">{String(add.error)}</p>}
    {search.isSuccess && !songs.length && <p role="status">没有找到歌曲，请换个关键词。</p>}
    <div className="music-results" role="list" aria-label="歌曲搜索结果" ref={scroll}>
      <div style={{ height: list.getTotalSize(), position: "relative" }}>
        {list.getVirtualItems().map(item => {
          const song = songs[item.index]!;
          const busy = queuedSongs.has(song.id);
          const details = [song.artist, song.album].filter(Boolean).join(" · ");
          return <div role="listitem" className="song music-row" key={song.id}
            style={{ height: item.size, transform: "translateY(" + item.start + "px)" }}>
            <div className="song-select"><Cover track={song} />
              <span><strong title={song.title}>{song.title}</strong><small title={details}>{details}</small></span>
            </div>
            <span className="duration">{song.duration > 0 && formatTime(song.duration)}</span>
            <span className="format">{song.quality || "暂无音源"}</span>
            <button className="button secondary" aria-label={"下载 " + song.title + " " + song.artist}
              disabled={isPreview || busy || add.isPending || !song.quality} onClick={() => add.mutate(song)}>
              <Download size={15} />下载
            </button>
          </div>;
        })}
      </div>
    </div>
  </>;
}
