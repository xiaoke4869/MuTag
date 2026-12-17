import { test } from "node:test";
import assert from "node:assert/strict";
import { miniLyrics, scrollTiming } from "../src/lib/mini-lyrics.ts";

const cues = [{ time: 2, text: "one\n第一句" }, { time: 5, text: "two\n第二句" }];

test("mini lyrics show one row per timestamp and use the song title before playback", () => {
  assert.deepEqual(miniLyrics(cues, -1, "Title", 12), { text: "Title", following: undefined, start: 0, end: 2 });
  assert.deepEqual(miniLyrics(cues, 0, "Title", 12), { text: "one", following: "two", start: 2, end: 5 });
  assert.deepEqual(miniLyrics(cues, 1, "Title", 12), { text: "two", following: undefined, start: 5, end: 12 });
  assert.equal(miniLyrics([], -1, "Title", 12).text, "Title");
});

test("scrolling leaves time to read both ends, including tightly spaced lyrics", () => {
  for (const seconds of [.15, 2, 5, 20]) {
    const { delay, duration } = scrollTiming(0, seconds, 340);
    assert.ok(delay > 0 && duration > 0);
    assert.ok(delay + duration < seconds * 1000);
  }
  assert.ok(scrollTiming(4, 0, 200).duration > 0);
});
