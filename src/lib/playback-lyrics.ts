import type { LyricSource } from "./tag-refresh";

export type Cue = { time: number; text: string };

export function parseLyrics(value: string) {
  const lines: string[] = [];
  const timed: Cue[] = [];
  const offset = Number(value.match(/\[offset:\s*([+-]?\d+)\s*\]/i)?.[1] ?? 0);
  for (const raw of value.split(/\r\n?|\n/)) {
    const line = raw.trim();
    if (!line || /^\[[a-z]+:.*\]$/i.test(line)) continue;
    const times: number[] = [];
    const text = line.replace(/^(?:\[\d+:[0-5]\d(?:[.:]\d{1,3})?\]\s*)+/, tags => {
      for (const match of tags.matchAll(/\[(\d+):([0-5]\d)(?:[.:](\d{1,3}))?\]/g)) {
        const ms = (Number(match[1]) * 60 + Number(match[2])) * 1000 + Number((match[3] ?? "").padEnd(3, "0"));
        if (Number.isSafeInteger(ms)) times.push(ms);
      }
      return "";
    }).replace(/<\d+:[0-5]\d(?:[.:]\d{1,3})?>/g, "").trim();
    if (!text) continue;
    lines.push(text);
    for (const time of times) timed.push({ time, text });
  }

  // Some plain-text exports prepend [00:00] to every line.
  const cues: Cue[] = [];
  if (timed.some(line => line.time > 0)) {
    for (const line of timed.sort((a, b) => a.time - b.time)) {
      const previous = cues.at(-1);
      const time = (line.time - offset) / 1000;
      if (previous && previous.time === time) {
        if (previous.text !== line.text) previous.text += "\n" + line.text;
      } else cues.push({ time, text: line.text });
    }
  }
  return { cues, text: lines.join("\n") };
}

export function playbackLyrics(embedded: string, sidecar: string, source?: LyricSource) {
  // A deliberate single-target write should win over the other, older copy.
  if (source === "sidecar" && sidecar) return parseLyrics(sidecar);
  const primary = parseLyrics(embedded);
  if (primary.cues.length || !sidecar || (source === "embedded" && primary.text)) return primary;
  const external = parseLyrics(sidecar);
  return external.cues.length || !primary.text ? external : primary;
}

export function currentCue(cues: Cue[], seconds: number) {
  let start = 0, end = cues.length;
  while (start < end) {
    const mid = (start + end) >>> 1;
    if (cues[mid]!.time <= seconds) start = mid + 1;
    else end = mid;
  }
  return start - 1;
}
