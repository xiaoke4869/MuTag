import { test } from "node:test";
import assert from "node:assert/strict";
import { currentCue, parseLyrics, playbackLyrics } from "../src/lib/playback-lyrics.ts";

test("LRC sorts repeated tags and groups translations, with a global offset", () => {
  const { cues } = parseLyrics("\ufeff[ti:Test]\r\n[00:10.2][00:02:20]Wind\r\n[00:02.200]<00:02.2>风\n[00:07]\n[offset:+200]");
  assert.deepEqual(cues, [{time: 2, text: "Wind\n风"}, {time: 10, text: "Wind"}]);
  assert.equal(currentCue(cues, 1.99), -1);
  assert.equal(currentCue(cues, 2), 0);
  assert.equal(currentCue(cues, 100), 1);
  assert.equal(currentCue(cues, 9.999), 0);
  assert.equal(parseLyrics("[offset:-50]\n[01:02.003]A").cues[0].time, 62.053);
});

test("prefer timed local lyrics and keep unsynced text readable", () => {
  const lrc = "[00:00]one\n[00:05.30]two";
  assert.deepEqual(playbackLyrics("plain", lrc), parseLyrics(lrc));
  assert.deepEqual(playbackLyrics(lrc, "[00:05]other"), parseLyrics(lrc));
  assert.deepEqual(playbackLyrics("[00:00]a\n[00:00]b", ""), { cues: [], text: "a\nb" });
  assert.deepEqual(playbackLyrics("", "[ar:Only metadata]"), { cues: [], text: "" });
});
