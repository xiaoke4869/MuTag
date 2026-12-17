import { useLayoutEffect, useMemo, useState } from "react";
import { skipToken, useQuery } from "@tanstack/react-query";
import { currentCue, playbackLyrics, type Cue } from "../lib/playback-lyrics";
import type { TagResult } from "../lib/tag-refresh";
import type { PlaybackText } from "../lib/services";

export function usePlaybackLyrics(id: string, tags?: Pick<PlaybackText, "embedded" | "sidecar"> & { source?: string }) {
  const { data: result } = useQuery<TagResult>({ queryKey: ["tag-result", id], queryFn: skipToken, gcTime: Infinity });
  const source = tags?.source === "embedded" || tags?.source === "sidecar" ? tags.source : result?.source;
  return useMemo(() => playbackLyrics(tags?.embedded || "", tags?.sidecar || "", source), [tags, source]);
}

export function useActiveLyric(cues: Cue[], position: number, playing: boolean) {
  const [active, setActive] = useState(() => currentCue(cues, position));
  // Wake on the next line between player polls. Pauses and seeks reset the timer.
  useLayoutEffect(() => {
    const start = performance.now();
    let timer: number;
    function sync() {
      const seconds = position + (playing ? (performance.now() - start) / 1000 : 0);
      const index = currentCue(cues, seconds);
      setActive(index);
      const next = cues[index + 1];
      if (playing && next && next.time - seconds <= 1) {
        timer = window.setTimeout(sync, Math.ceil((next.time - seconds) * 1000));
      }
    }
    sync();
    return () => window.clearTimeout(timer);
  }, [position, playing, cues]);
  return active;
}
