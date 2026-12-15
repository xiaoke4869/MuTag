import type { QueryClient } from "@tanstack/react-query";
import type { TagPatch } from "../mygo";

export type LyricSource = "embedded" | "sidecar";
type Notice = { text: string; warn: boolean; page?: "标签" | "歌词" };
export type TagResult = Notice & { undo: boolean; source?: LyricSource; previousSource?: LyricSource };

function savedSource(patch: TagPatch | undefined, old?: TagResult) {
  if (!patch) return old?.previousSource;
  if (!patch.lyrics) return old?.source;
  return patch.sidecarOnly ? "sidecar" : "embedded";
}

// Both single and batch writes refresh the affected file. The caller refreshes
// the library once for the entire operation, even for a large batch.
export async function refreshWrittenTrack(client: QueryClient, id: string, patch: TagPatch | undefined, notice: Notice) {
  client.setQueryData<TagResult>(["tag-result", id], old => ({
    ...notice, undo: !!patch,
    source: savedSource(patch, old),
    previousSource: patch ? old?.source : undefined,
  }));
  // An initial cover read can still be pending when the write completes.
  // Discard that read before refetching both the tags and their cover subquery.
  const file = { queryKey: ["tagset", id] };
  await client.cancelQueries(file);
  // Online matches can refresh on the next search without delaying a local save.
  await Promise.all([
    client.invalidateQueries(file),
    client.invalidateQueries({ queryKey: ["candidates", id], refetchType: "none" }),
    client.invalidateQueries({ queryKey: ["lyrics", id], refetchType: "none" }),
  ]);
}
