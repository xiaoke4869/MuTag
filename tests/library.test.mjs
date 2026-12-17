import { test } from "node:test";
import assert from "node:assert/strict";
import { albumGroups, filterTracks, candidatePatch, batchCoverPatch, audioPlayable, renamePlan, bestMatch } from "../src/lib/track-utils.ts";
import { LibraryService, SettingsService, TagsService } from "../src/lib/preview.ts";

const tracks = await LibraryService.listTracks({ offset: 0, limit: 100 });

test("tag results follow enabled providers independently of cover and lyric sources", async t => {
  const saved = await SettingsService.get();
  t.after(() => SettingsService.save(saved));
  const { id, title, artist, album } = tracks[0];
  for (const enabled of [["musicbrainz"], ["musicbrainz", "netease"], ["netease"], []]) {
    const providers = saved.providers.map(p => ({ ...p, enabled: ["coverart", "lrclib", ...enabled].includes(p.id) }));
    await SettingsService.save({ ...saved, providers });
    const { items } = await TagsService.searchTags(id, title, artist, album, "");
    assert.deepEqual(new Set(items.map(item => item.provider)), new Set(enabled));
    assert.equal(new Set(items.map(item => item.id)).size, items.length);
  }
});

test("combine search and format across the library without mutating the queue", () => {
  const original = tracks.map(t => t.id);
  const rows = filterTracks(tracks, "  ", "MP3", "duration", true);
  assert.deepEqual(rows.map(t => t.title), ["夏夜晚风", "Ocean Breeze", "Low Tide"]);
  assert.deepEqual(filterTracks(tracks, "noAH", "all", "duration", false).map(t => t.title), ["Low Tide", "Ocean Breeze"]);
  assert.deepEqual(tracks.map(t => t.id), original);
  assert.equal(audioPlayable("flac"), true);
  assert.equal(audioPlayable("APE"), false);
});

test("albums with the same name and different album artists stay separate", () => {
  const album = tracks[0];
  const other = { ...album, albumArtist: "Another artist" };
  assert.equal(albumGroups([album, other]).length, 2);
  assert.equal(albumGroups([album, other], true).length, 1);
});

test("review excludes existing or unchecked fields and does not write unselected artwork", () => {
  const c = { fields: [
    { key: "year", current: "", proposed: "2024" },
    { key: "title", current: "Old", proposed: "New" },
    { key: "album", current: "", proposed: "Unselected" },
    { key: "artist", current: "A", proposed: "A" },
  ], coverUrl: "cover.jpg" };
  const fields = new Set(["year", "title", "artist"]);
  const patch = candidatePatch("id", c, fields, false, false);
  assert.deepEqual(patch.fields, { year: "2024" });
  assert.equal(patch.coverUrl, "");
  assert.equal(patch.writeSidecar, false);
  assert.deepEqual(candidatePatch("id", c, fields, true, true).fields, { year: "2024", title: "New" });
});

test("preview write and undo preserve the original track", async () => {
  const t = tracks.find(t => t.status === "untagged");
  const before = await TagsService.read(t.id);
  const [c] = await TagsService.candidates(t.id);
  await TagsService.apply(candidatePatch(t.id, c, new Set(["year"]), false, false));
  const edited = await TagsService.read(t.id);
  assert.equal(edited.year, 2023);
  assert.equal(edited.genre, before.genre);
  await TagsService.undo(t.id);
  assert.deepEqual(await TagsService.read(t.id), before);
  await assert.rejects(TagsService.undo(t.id));
});

test("batch artwork rewrites existing covers independently of text overwrite policy", () => {
  const c = { provider: "musicbrainz", coverUrl: "https://example.org/front.jpg" };
  const enabled = ["musicbrainz", "coverart"];
  for (const hasCover of [false, true]) {
    assert.deepEqual(batchCoverPatch(c, hasCover, enabled, true), { coverUrl: c.coverUrl, rewriteCover: true });
    assert.deepEqual(batchCoverPatch(c, hasCover, enabled, false), { coverUrl: "", rewriteCover: false });
  }
  for (const providers of [["musicbrainz"], ["coverart"], []]) {
    assert.deepEqual(batchCoverPatch(c, false, providers, true), { coverUrl: "", rewriteCover: false });
    assert.deepEqual(batchCoverPatch(c, true, providers, true), { coverUrl: "", rewriteCover: true });
  }
  assert.equal(batchCoverPatch({ ...c, provider: "netease" }, false, ["netease"], true).coverUrl, c.coverUrl);
  for (const candidate of [undefined, { ...c, coverUrl: "" }]) {
    assert.deepEqual(batchCoverPatch(candidate, true, enabled, true), { coverUrl: "", rewriteCover: true });
    assert.deepEqual(batchCoverPatch(candidate, false, enabled, true), { coverUrl: "", rewriteCover: false });
  }
});

test("unchanged batch text still produces a cover-only write without enabling text overwrite", () => {
  const candidate = { provider: "netease", coverUrl: "https://example.org/front.jpg", fields: [
    { key: "title", current: "Same", proposed: "Same" },
    { key: "artist", current: "Keep", proposed: "Other" },
  ] };
  const patch = candidatePatch("id", candidate, new Set(["title", "artist"]), false, false);
  Object.assign(patch, batchCoverPatch(candidate, true, ["netease"], true));
  assert.deepEqual(patch.fields, {});
  assert.equal(patch.overwrite, false);
  assert.equal(patch.lyrics, "");
  assert.equal(patch.rewriteCover, true);
  assert.equal(patch.coverUrl, candidate.coverUrl);
});

test("generated covers are absent and template output keeps the extension", () => {
  assert.ok(tracks.every(t => !t.coverUrl));
  const t = tracks.find(t => t.title === "远山");
  assert.equal(renamePlan(t, "{标题}-{艺术家}").next, "远山-林屿.flac");
  assert.equal(renamePlan(t, "{艺术家} {音轨号} {专辑}").next, "林屿 1 山谷来信.flac");
  for (const template of ["", "../{标题}", "{年份}-{标题}", "{未知}", "{艺术家", "{标题}"]) {
    assert.ok(renamePlan(t, template).error, template);
  }
  assert.equal(renamePlan({ ...t, artist: "A/B" }, "{艺术家}-{标题}").stem, "A_B-远山");
});

test("batch matching skips samples, low scores and different artists", async () => {
  const t = tracks[0];
  const [sample] = await TagsService.candidates(t.id);
  const good = { ...sample, provider: "musicbrainz" };
  const bad = [sample, { ...good, artist: "Other" }, { ...good, score: 0.8 }];
  assert.equal(bestMatch(t, bad, 0.92, false), undefined);
  assert.equal(bestMatch(t, [...bad, good], 0.92, false), good);
  assert.equal(bestMatch(t, [sample], 0.92, true), sample);
});

test("manual edits and complete lyrics survive a rename, undo keeps the new path", async () => {
  const t = tracks[0];
  const before = await TagsService.read(t.id);
  const lyrics = await TagsService.lyrics(t.title, t.artist, t.album);
  assert.match(lyrics, /\[00:00.00\][\s\S]*\n\n[\s\S]*\[01:04.00\]/);
  await TagsService.apply({ trackId: t.id, overwrite: true, fields: { genre: "", comment: "备注" }, lyrics });
  const path = await TagsService.rename(t.id, "New");
  const changed = await TagsService.read(t.id);
  assert.equal(changed.genre, "");
  assert.equal(changed.comment, "备注");
  assert.equal(changed.lyrics, lyrics);
  await TagsService.undo(t.id);
  const after = await TagsService.read(t.id);
  assert.equal(after.path, path);
  assert.equal(after.genre, t.genre);
  assert.equal(after.lyrics, before.lyrics);
});

test("review reasons block batch preselection even for a perfect score", async () => {
  const t = tracks[0];
  const [sample] = await TagsService.candidates(t.id);
  for (const review of ["时长未知", "多个版本同分", "版本标记不同"]) {
    assert.equal(bestMatch(t, [{ ...sample, score: 1, review }], 0.5, true), undefined);
  }
});

test("plain text and dummy timecodes cannot be exported as LRC", async () => {
  const { timedLyrics } = await import("../src/lib/track-utils.ts");
  for (const text of ["pure", "[00:00.00]a\n[00:00]b", "[ti:hello]", "[00:75]a"]) {
    assert.equal(timedLyrics(text), false);
  }
  assert.equal(timedLyrics("[00:00.00][01:03.20]a"), true);
});

test("sidecar-only write leaves embedded lyrics independent through undo", async () => {
  const t = tracks[1];
  const prev = await TagsService.read(t.id);
  const result = await TagsService.searchLyrics(t.id, t.title, t.artist, t.album, "lrclib");
  assert.equal(result.items.length, 2);
  assert.ok(result.items[1].review);
  await TagsService.apply({ trackId: t.id, fields: {}, lyrics: result.items[0].text, sidecarOnly: true, writeSidecar: true });
  const now = await TagsService.read(t.id);
  assert.equal(now.embedded, prev.embedded);
  assert.equal(now.sidecar, result.items[0].text);
  await TagsService.undo(t.id);
  assert.deepEqual(await TagsService.read(t.id), prev);
});
