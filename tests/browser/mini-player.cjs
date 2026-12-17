// Run against dev:web with Playwright available on NODE_PATH.
const { chromium } = require("playwright");
const assert = require("node:assert/strict");
const { mkdir } = require("node:fs/promises");

(async () => {
  const browser = await chromium.launch({
    executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE || undefined,
    args: ["--mute-audio"],
  });
  try {
    const context = await browser.newContext({ viewport: { width: 440, height: 151 }, deviceScaleFactor: 2 });
    const page = await context.newPage();
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    await page.route("**/src/lib/preview.ts*", async route => {
      const response = await route.fetch();
      await route.fulfill({ response, body: (await response.text()).replace("天色慢慢落在海面", "我把今天折成小船放进晚霞里") });
    });
    // Start outside; entering the window must reveal controls without a click.
    await page.mouse.move(-1, -1);
    await page.goto(process.env.MINI_PLAYER_URL || "http://localhost:5173/?mini=1");
    await page.waitForSelector(".mini-current[data-overflow]");
    const state = () => page.evaluate(() => {
      const lyrics = document.querySelector(".mini-lyrics");
      const current = document.querySelector(".mini-current > div");
      const next = document.querySelector(".mini-following");
      const controls = document.querySelector(".mini-controls");
      return {
        controls: getComputedStyle(controls).opacity,
        window: getComputedStyle(document.querySelector(".mini-window")).opacity,
        filter: getComputedStyle(lyrics).filter,
        color: getComputedStyle(current).color,
        nextFilter: getComputedStyle(next).filter,
        nextVisible: next.offsetHeight > 0,
        font: getComputedStyle(current).fontSize,
        top: controls.getBoundingClientRect().top,
        offset: getComputedStyle(current.parentElement).getPropertyValue("--mini-offset"),
      };
    });
    const settle = () => page.waitForTimeout(350);
    await settle();
    const initial = await state();
    assert.equal(initial.controls, "0");
    assert.equal(initial.window, "0");
    assert.equal(initial.filter, "none");
    assert.equal(initial.color, "rgb(255, 255, 255)");
    assert.equal(initial.nextFilter, "blur(3px)");
    assert.equal(initial.nextVisible, true);
    await page.evaluate(() => document.querySelector(".mini-toggle").focus());
    await settle();
    assert.equal((await state()).controls, "0", "automatic focus must not reveal controls");
    await page.evaluate(() => document.activeElement.blur());
    await mkdir("build/mini-check", { recursive: true });
    await page.screenshot({ path: "build/mini-check/first-open.png" });
    await page.mouse.move(210, 75);
    await settle();
    const hovered = await state();
    assert.equal(hovered.controls, "1");
    assert.equal(hovered.window, "1");
    assert.equal(hovered.filter, "blur(8px)");
    assert.equal(hovered.top, initial.top, "controls should fade in place");
    await page.screenshot({ path: "build/mini-check/hover-fixed.png" });
    assert.equal(await page.getByRole("button", { name: "小窗歌词动画" }).count(), 0);
    const progress = page.getByRole("slider", { name: "小窗播放进度" });
    assert.equal(await progress.isDisabled(), true, "no active track cannot seek");
    await page.locator(".mini-toggle").click();
    await progress.waitFor({ state: "visible" });
    await page.waitForFunction(() => !document.querySelector('.mini-progress input').disabled);
    await progress.fill("65.5");
    await page.waitForTimeout(600);
    assert.ok(Math.abs(Number(await progress.inputValue()) - 65.5) < 1, "seek must update player position");
    const fill = await progress.evaluate(input => parseFloat(input.style.getPropertyValue("--range-fill")));
    assert.ok(Math.abs(fill - 25) < 1, "65.5 of 262 seconds must fill one quarter");
    await progress.fill("0");
    await page.waitForTimeout(400);
    await page.mouse.move(-1, -1);
    await settle();
    assert.equal((await state()).controls, "0");
    assert.equal((await state()).filter, "none");
    await page.waitForTimeout(2200);
    assert.ok(parseFloat((await state()).offset) > 0, "long lyrics should scroll");
    await page.locator(".mini-toggle").evaluate(button => button.click());
    await page.setViewportSize({ width: 300, height: 96 });
    await settle();
    const bounds = await page.locator(".mini-progress").boundingBox();
    assert.ok(bounds.x >= 0 && bounds.x + bounds.width <= 300 && bounds.y + bounds.height <= 96,
      "progress must fit at the native minimum window size");
    await page.setViewportSize({ width: 440, height: 112 });
    await settle();
    assert.equal((await state()).nextVisible, false);
    await page.setViewportSize({ width: 440, height: 151 });
    await settle();
    assert.equal((await state()).nextVisible, true);
    assert.equal((await state()).controls, "0");
    await page.keyboard.press("Shift+Tab");
    await settle();
    assert.equal((await state()).controls, "1", "Tab navigation must reveal controls");
    await page.evaluate(() => window.dispatchEvent(new Event("blur")));
    await settle();
    assert.equal((await state()).controls, "0", "losing window focus must hide controls");
    await page.locator('[title="下一首"]').evaluate(button => button.click());
    await settle();
    assert.equal((await state()).font, initial.font, "short text must keep the same font size");
    // Main and mini windows share preferences without a reload.
    const main = await context.newPage();
    await main.setViewportSize({ width: 1280, height: 820 });
    await main.goto(new URL("/settings", page.url()).href);
    await main.getByRole("button", { name: "歌词小窗", exact: true }).click();
    const choose = async (name, option) => {
      await main.getByRole("combobox", { name, exact: true }).click();
      await main.getByRole("option", { name: option, exact: true }).click();
    };
    await choose("小窗歌词动画", "逐字化雾");
    await page.waitForSelector('.mini-lyrics[data-effect="focus-stream"]');
    for (const [id, label] of [["artwork", "封面柔焦"], ["gradient", "静态渐变"], ["solid", "纯色"], ["flow", "流动色彩"]]) {
      await choose("小窗背景效果", label);
      await page.waitForSelector('.mini-player[data-background="' + id + '"]');
    }
    await main.getByRole("switch", { name: "显示小窗背景" }).uncheck();
    await page.waitForSelector('.mini-player[data-background="none"]');
    assert.equal(await page.locator(".player-backdrop,.mini-artwork").count(), 0);
    assert.equal(await page.evaluate(() => getComputedStyle(document.body).backgroundColor), "rgba(0, 0, 0, 0)");
    await page.reload();
    await page.waitForSelector('.mini-player[data-background="none"] .mini-lyrics[data-effect="focus-stream"]');
    await main.getByRole("switch", { name: "显示小窗背景" }).check();
    await page.waitForSelector('.mini-player[data-background="flow"]');
    await main.close();
    assert.deepEqual(errors, []);
    console.log("PASS mini-player hover without activation, proportional seek, minimum sizing, lyrics, keyboard, backgrounds and cross-window preferences");
  } finally {
    await browser.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
