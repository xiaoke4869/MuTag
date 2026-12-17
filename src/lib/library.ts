import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { LibraryService, PlayerService, TagsService, type Track, type PlayerState } from "./services";
import { audioPlayable } from "./track-utils";

async function loadTracks(signal: AbortSignal) {
  const tracks: Track[] = [];
  // The SQLite adapter caps each response at 1,000 records.
  for (let offset = 0; ; offset += 1000) {
    signal.throwIfAborted();
    const page = await LibraryService.listTracks({ search: "", artist: "", album: "", limit: 1000, offset }) || [];
    tracks.push(...page);
    if (page.length < 1000) return tracks;
  }
}
export function useTracks(enabled = true) {
  return useQuery({ enabled, queryKey: ["tracks"], queryFn: ({ signal }) => loadTracks(signal), staleTime: Infinity });
}
export function useTrackCover(id: string, fallback = "") {
  // Local artwork can change without the library's coverUrl changing.
  const artwork = useQuery({
    queryKey: ["tagset", id, "cover"], queryFn: () => TagsService.cover(id),
    enabled: !!id, retry: false, gcTime: 0,
  });
  return artwork.data || fallback;
}
export function playable(t: Track) { return t.status !== "missing" && audioPlayable(t.format); }
export function usePlay() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async ({ rows, id }: { rows: Track[]; id: string }) => {
      const ids = rows.filter(playable).map(t => t.id);
      const index = ids.indexOf(id);
      if (index < 0) throw new Error("该文件暂时无法播放");
      const current = client.getQueryData<PlayerState>(["player"]);
      if (id === current?.trackId && ["playing", "paused"].includes(current.status)) {
        await PlayerService.toggle();
      } else {
        await PlayerService.setQueue(ids, index);
        client.setQueryData(["queue"], ids);
        await PlayerService.play(id);
      }
    },
    onSettled: () => client.invalidateQueries({ queryKey: ["player"] }),
  });
}
