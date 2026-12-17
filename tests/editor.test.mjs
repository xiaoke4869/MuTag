import test from "node:test";
import assert from "node:assert/strict";
import { applyCandidate, tagPatch, lyricPatch } from "../src/lib/editor.ts";

test("preview respects empty fields, manual edits and single-field restores", () => {
  const before = { title: "Original", artist: "A", album: "", year: "2023", comment: "note" };
  const candidate = { fields: [
    { key: "title", proposed: "Live" }, { key: "artist", proposed: "" },
    { key: "album", proposed: "Concert" }, { key: "year", proposed: "2025" },
    { key: "unknown", proposed: "x" },
  ] };
  assert.deepEqual(applyCandidate(before, candidate, false, {}), { ...before, album: "Concert" });
  const result = applyCandidate(before, candidate, true, { year: before.year, comment: " ", album: " Custom " });
  assert.equal(result.title, "Live");
  assert.equal(result.artist, "A");
  const patch = tagPatch("a", before, result, "cover.jpg");
  assert.deepEqual(patch.fields, { title: "Live", album: "Custom", comment: "" });
  assert.equal(patch.coverUrl, "cover.jpg");
  assert.equal(patch.lyrics, "");
  assert.equal(patch.writeSidecar, false);
  assert.equal(before.title, "Original");
});

test("lyric writes never include draft fields or cover and only replace selected targets", () => {
  const original = { embedded: "old", sidecar: "old lrc", hasSidecar: true };
  const text = "[00:05]new";
  const both = { embed: true, external: true };
  const lrc = lyricPatch("a", original, text, { ...both, embed: false });
  assert.deepEqual(lrc, { trackId: "a", fields: {}, coverUrl: "", rewriteCover: false, overwrite: true, lyrics: text,
    writeSidecar: true, replaceSidecar: true, sidecarOnly: true });
  const embedded = lyricPatch("a", original, text, { ...both, external: false });
  assert.equal(embedded.lyrics, text);
  assert.equal(embedded.writeSidecar, false);
  assert.equal(embedded.replaceSidecar, false);
  assert.equal(lyricPatch("a", original, text, both).sidecarOnly, false);
  assert.equal(lyricPatch("a", original, "old", both).sidecarOnly, true);
  assert.equal(lyricPatch("a", original, "old lrc", both).writeSidecar, false);
  assert.equal(lyricPatch("a", original, text, { embed: false, external: false }).lyrics, "");
  const existing = { ...original, embedded: text };
  assert.equal(lyricPatch("a", existing, text, { embed: true, external: false }).lyrics, "");
  const refresh = lyricPatch("a", existing, text, { embed: true, external: false }, true);
  assert.equal(refresh.lyrics, text);
  assert.equal(refresh.writeSidecar, false);
  assert.equal(lyricPatch("a", existing, text, { embed: false, external: true }, true).sidecarOnly, true);
});
