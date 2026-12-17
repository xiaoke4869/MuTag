// Run against dev:web with Playwright available on NODE_PATH.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const { mkdir } = require("node:fs/promises");

(async () => {
  const browser = await chromium.launch({
    channel: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE ? undefined : "chrome",
    executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE || undefined,
    args: ["--mute-audio"],
  });
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 820 } });
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    await page.goto(process.env.PLAYER_TEST_URL || "http://localhost:5173/");
    const scenes = () => page.getByRole("dialog", { name: "场景模式", exact: true });
    const openPlayer = () => page.getByRole("button", { name: "展开播放与歌词", exact: true }).click();
    const openScenes = () => page.locator(".now-toolbar").getByRole("button", { name: "场景模式", exact: true }).click();
    const service = (action, ...args) => page.evaluate(async ({ action, args }) => {
      const { PlayerService } = await import("/src/lib/services.ts");
      return PlayerService[action](...args);
    }, { action, args });
    await openPlayer();
    await openScenes();
    assert.equal(await scenes().getByRole("button", { name: /专辑与歌词/ }).getAttribute("aria-pressed"), "true");
    await scenes().getByRole("button", { name: /歌词欣赏/ }).click();
    await page.waitForFunction(() => document.querySelector(".now-playing")?.dataset.scene === "lyrics");
    await page.keyboard.press("Escape");
    await scenes().waitFor({ state: "detached" });
    assert.equal(await page.locator(".now-album").isVisible(), false);
    const geometry = await page.locator(".lyrics-window").evaluate(element => {
      const r = element.getBoundingClientRect();
      return { x: r.x + r.width / 2, width: r.width, align: getComputedStyle(element).textAlign, viewport: innerWidth };
    });
    assert.equal(geometry.align, "center");
    assert.ok(Math.abs(geometry.x - geometry.viewport / 2) < 2);
    assert.ok(geometry.width > 900);
    await mkdir("build/player-check", { recursive: true });
    await page.screenshot({ path: "build/player-check/lyrics-scene.png" });
    await page.getByRole("button", { name: "收起播放器", exact: true }).click();
    await page.locator(".now-playing").waitFor({ state: "detached" });
    await openPlayer();
    assert.equal(await page.locator(".now-playing").getAttribute("data-scene"), "lyrics");
    await page.reload();
    await openPlayer();
    assert.equal(await page.locator(".now-playing").getAttribute("data-scene"), "lyrics");
    assert.equal(await page.getByRole("button", { name: "歌曲书签", exact: true }).count(), 0);
    await page.locator(".play-toggle").click();
    await page.locator('.play-toggle[title="暂停"]').waitFor();
    await page.locator(".play-toggle").click();
    await page.locator('.play-toggle[title="播放"]').waitFor();
    await service("seek", 30);
    const emptyStar = () => page.getByRole("button", { name: "选择高光片段", exact: true });
    const savedStar = () => page.getByRole("button", { name: "取消高光片段", exact: true });
    const confirm = () => page.getByRole("button", { name: "确认高光片段", exact: true });
    const rail = () => page.locator(".highlight-rail");
    async function dragRange(from, to) {
      const box = await rail().boundingBox();
      await page.mouse.move(box.x + box.width * from, box.y + box.height / 2);
      await page.mouse.down();
      await page.mouse.move(box.x + box.width * to, box.y + box.height / 2, { steps: 15 });
      await page.mouse.up();
    }
    await emptyStar().click();
    await dragRange(.18, .4);
    await confirm().waitFor();
    const endHandle = page.getByRole("slider", { name:"高光结束时间", exact:true });
    const endBefore = Number(await endHandle.getAttribute("aria-valuenow"));
    const handleBox = await endHandle.boundingBox();
    await page.mouse.move(handleBox.x + handleBox.width / 2, handleBox.y + handleBox.height / 2);
    await page.mouse.down();
    await page.mouse.move(handleBox.x + handleBox.width / 2 + 3, handleBox.y + handleBox.height / 2, {steps:3});
    await page.mouse.up();
    assert.ok(Number(await endHandle.getAttribute("aria-valuenow")) > endBefore);
    const before = await page.getByRole("slider", { name: "高光开始时间", exact: true }).getAttribute("aria-valuenow");
    await page.getByRole("slider", { name: "高光开始时间", exact: true }).focus();
    await page.keyboard.press("ArrowRight");
    assert.ok(Number(await page.getByRole("slider", { name: "高光开始时间", exact: true }).getAttribute("aria-valuenow")) > Number(before));
    await page.screenshot({ path: "build/player-check/highlight-selection.png" });
    await confirm().click();
    await savedStar().waitFor();
    assert.equal(await savedStar().getAttribute("aria-pressed"), "true");
    let state = await service("state");
    const firstTrack = state.trackId;
    const saved = state.highlight;
    assert.ok(saved.start > 40 && saved.end > 100 && saved.end < 110, JSON.stringify(saved));
    assert.equal(state.status, "paused");
    assert.equal(await page.locator(".player-progress").getAttribute("data-editing"), null);
    await page.screenshot({ path: "build/player-check/highlight-saved.png" });
    await service("next");
    assert.equal((await service("state")).highlight, null);
    await service("prev");
    assert.deepEqual((await service("state")).highlight, saved);
    await page.reload();
    await page.locator(".play-toggle").click();
    await savedStar().waitFor();
    assert.deepEqual((await service("state")).highlight, saved);
    await savedStar().click();
    await emptyStar().waitFor();
    assert.equal((await service("state")).highlight, null);
    await emptyStar().click();
    await dragRange(.6, .3); // reverse drag
    await confirm().waitFor();
    await page.keyboard.press("Escape");
    assert.equal(await confirm().count(), 0);
    assert.equal((await service("state")).highlight, null);
    // Keyboard-only range selection and confirmation.
    await emptyStar().click();
    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("Enter");
    await savedStar().waitFor();
    await savedStar().click();
    await emptyStar().waitFor();
    await service("toggle");
    await service("seek", 262);
    await emptyStar().click();
    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("Enter");
    await savedStar().waitFor();
    assert.ok((await service("state")).highlight.end <= 262);
    await savedStar().click();
    await emptyStar().waitFor();
    await service("saveHighlight", firstTrack, 60, 90);
    const settings = (value) => page.evaluate(async value => {
      const {SettingsService} = await import("/src/lib/services.ts");
      await SettingsService.save({ ...await SettingsService.get(), playHighlights:value });
    }, value);
    // No preference has been saved yet. Highlights should play by default.
    await service("play", firstTrack);
    assert.ok((await service("state")).position >= 60);
    await service("seek", 120);
    assert.ok((await service("state")).position < 90.1);
    await settings(false);
    await service("play", firstTrack);
    assert.ok((await service("state")).position < 1);
    // The WebAudio end callback advances without state polling.
    for (const mode of ["order", "repeat", "shuffle", "single"]) {
      await service("setMode", mode);
      await service("setQueue", [firstTrack, "preview-tidal1"], 0);
      await service("play", firstTrack);
      await service("saveHighlight", firstTrack, 1, 1.2);
      await settings(true);
      await service("play", firstTrack);
      await page.waitForTimeout(360);
      state=await service("state");
      assert.equal(state.trackId, mode === "single" ? firstTrack : "preview-tidal1", mode);
      await settings(false);
    }
    await service("setMode", "order");
    await service("play", firstTrack);
    await service("removeHighlight", firstTrack);
    await openPlayer();
    await openScenes();
    await scenes().getByRole("button", { name: /专辑与歌词/ }).click();
    await page.keyboard.press("Escape");
    assert.equal(await page.locator(".now-album").isVisible(), true);
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.setViewportSize({ width: 390, height: 844 });
    await openScenes();
    await scenes().getByRole("button", { name: /歌词欣赏/ }).click();
    const drawer = await scenes().boundingBox();
    assert.ok(drawer.width <= 390 && drawer.x >= 0);
    await page.screenshot({ path: "build/player-check/mobile-scenes.png" });
    await page.keyboard.press("Escape");
    const mobile = await page.locator(".lyrics-window").boundingBox();
    assert.ok(mobile.height > 300 && mobile.width > 280, JSON.stringify(mobile));
    assert.equal(await page.locator(".now-album").isVisible(), false);
    assert.equal(await page.locator(".lyrics-window").evaluate(element => getComputedStyle(element).textAlign), "center");
    await emptyStar().click();
    await dragRange(.12, .86);
    await confirm().waitFor();
    const confirmation = await confirm().boundingBox();
    assert.ok(confirmation.x >= 0 && confirmation.x + confirmation.width <= 390);
    await page.screenshot({ path: "build/player-check/highlight-mobile.png" });
    assert.equal(await page.locator(".highlight-particles i").first().evaluate(e => getComputedStyle(e).animationName), "none");
    await confirm().click();
    await savedStar().waitFor();
    await page.getByRole("button", { name: "收起播放器", exact: true }).click();
    await page.locator(".now-playing").waitFor({ state:"detached" });
    assert.equal(await savedStar().isVisible(), true);
    await page.getByRole("link", { name:"设置", exact:true }).click();
    const playbackSwitch = page.getByRole("switch", { name:/播放高光片段/ });
    assert.equal(await playbackSwitch.isChecked(), false);
    await playbackSwitch.check();
    await page.getByRole("button", { name:"保存设置", exact:true }).click();
    await page.getByRole("status").filter({hasText:"已保存"}).waitFor();
    assert.equal(await page.evaluate(async () => (await (await import('/src/lib/services.ts')).SettingsService.get()).playHighlights),true);
    await page.screenshot({ path: "build/player-check/highlight-settings.png" });
    await page.reload();
    await playbackSwitch.waitFor();
    assert.equal(await playbackSwitch.isChecked(), true);
    assert.deepEqual(errors, []);
    console.log("PASS scenes, preference persistence, centered mobile lyrics, single highlight drag/keyboard/save/remove, persistence, all modes, global preference and Escape");
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
