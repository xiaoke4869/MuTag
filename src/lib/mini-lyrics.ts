import type { Cue } from "./playback-lyrics";

// Each row represents one timestamp, even for bilingual LRC files.
export function miniLyrics(cues: Cue[], active: number, title: string, duration: number) {
  const current = cues[active];
  const next = cues[active + 1];
  return {
    text: current?.text.split("\n", 1)[0] || title || "MuTag",
    following: current ? next?.text.split("\n", 1)[0] : undefined,
    start: current?.time ?? 0,
    end: next?.time ?? duration,
  };
}

// Leave a short reading pause at each end. A seek or resize uses the same
// fraction of the line instead of starting another scroll at the first word.
export function scrollTiming(start: number, end: number, overflow: number) {
  const span = end > start ? (end - start) * 1000 : 6000;
  const delay = Math.min(800, span * .2);
  const duration = Math.min(span - delay * 2, Math.max(2200, overflow * 32));
  return { delay, duration };
}
