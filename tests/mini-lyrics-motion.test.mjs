import { test } from "node:test";
import assert from "node:assert/strict";
import { lyricCharacters, miniCharacterMotion, miniLyricEffect, miniLyricEffects } from "../src/lib/mini-lyrics-motion.ts";

test("mini lyrics expose only their own three motion preferences", () => {
  assert.deepEqual(miniLyricEffects.map(({ id }) => id), ["focus-original", "focus-stream", "focus-bloom"]);
  assert.equal(miniLyricEffect("fade"), "focus-original");
  assert.equal(miniLyricEffect("focus-bloom"), "focus-bloom");
});

test("mini lyric motion keeps grapheme clusters together and staggers the three effects", () => {
  assert.deepEqual(lyricCharacters("你👩‍🎤好"), ["你", "👩‍🎤", "好"]);
  const stream = [0, 1, 2].map(index => miniCharacterMotion("focus-stream", index, 3));
  const bloom = [0, 1, 2].map(index => miniCharacterMotion("focus-bloom", index, 3));
  assert.ok(stream[0].delay < stream[1].delay && stream[1].delay < stream[2].delay);
  assert.ok(bloom[1].delay < bloom[0].delay && bloom[1].delay < bloom[2].delay);
  assert.equal(stream[1].keyframes.at(-1)?.filter, "blur(0em)");
});
