import { test } from "node:test";
import assert from "node:assert/strict";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { refreshWrittenTrack } from "../src/lib/tag-refresh.ts";
import { playbackLyrics } from "../src/lib/playback-lyrics.ts";

const notice = { text: "已写入", warn: false };

test("writing refreshes live tags and artwork, ignoring an older initial cover read", async t => {
  const client = new QueryClient();
  const tags = ["tagset", "playing"];
  const cover = [...tags, "cover"];
  const pending = Promise.withResolvers();
  let coverReads = 0;
  let otherReads = 0;
  const player = { trackId: "playing", position: 112, status: "playing" };
  client.setQueryData(["player"], player);
  client.setQueryData(tags, { embedded: "before" });
  const observe = (queryKey, queryFn) => {
    const observer = new QueryObserver(client, { queryKey, queryFn, staleTime: Infinity });
    t.after(observer.subscribe(() => {}));
  };
  observe(tags, async () => ({ embedded: "after" }));
  observe(cover, () => ++coverReads === 1 ? pending.promise : Promise.resolve("new.jpg"));
  observe(["tagset", "other", "cover"], async () => { otherReads++; return "other.jpg"; });
  await refreshWrittenTrack(client, "playing", { lyrics: "after", coverUrl: "new.jpg" }, notice);
  pending.resolve("old.jpg");
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(client.getQueryData(cover), "new.jpg");
  assert.equal(client.getQueryData(tags).embedded, "after");
  assert.equal(otherReads, 1);
  assert.equal(client.getQueryData(["player"]), player);
});

test("the last lyrics destination survives tag edits and is restored by undo", async () => {
  const client = new QueryClient();
  const write = patch => refreshWrittenTrack(client, "a", patch, notice);
  const source = () => client.getQueryData(["tag-result", "a"]).source;
  const sidecar = "[00:15]new LRC";
  await write({ sidecarOnly: true, lyrics: sidecar });
  assert.equal(playbackLyrics("[00:10]old", sidecar, source()).text, "new LRC");
  await write({ lyrics: "", fields: { title: "new title" } });
  assert.equal(source(), "sidecar");
  await write({ lyrics: "new plain text" });
  assert.equal(playbackLyrics("new plain text", sidecar, source()).text, "new plain text");
  await write(undefined);
  assert.equal(source(), "sidecar");
  assert.equal(client.getQueryData(["tag-result", "a"]).undo, false);
});
