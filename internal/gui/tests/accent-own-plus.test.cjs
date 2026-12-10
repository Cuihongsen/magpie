// Run with Node's test runner and Playwright on the module path; see README.md.
// Settings → General → Accent color: the last swatch, a colour of the
// reader's own, is an empty ring with a plus until one is picked (the
// owner, 11-23: 「这个加号竟然不在圆心」). The plus was a typed "+",
// placed where its font's metrics put it, so its ink sat off the circle's
// centre. Measured by pixel scan, its ink's centre is the circle's centre
// to half a CSS pixel, and its arms are as long across as down, in both
// engines, light and dark, in en and zh, at 1x, 2x and 3x screens and at
// 1.5x (the 150% text size, a zoom of the window, on a 1x screen).
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { watchSettingsReads, settingsDrawn } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");

function serve(lang, theme) {
  const settings = { lang, theme, searchVendors: [], searchAPIs: [] };
  return async (r) => {
    const url = new URL(r.request().url());
    const json = (data) => r.fulfill({ json: data });
    if (url.pathname === "/boot.js") return r.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = ${JSON.stringify({ lang, theme, web: false, look: "," })};` });
    if (url.pathname === "/wails/runtime.js") return r.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings });
    if (url.pathname === "/api/settings") return json(settings);
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true, url: "http://127.0.0.1:3999" } });
    if (url.pathname === "/api/groups") return json({ models: [], groups: [], pools: [] });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await r.fulfill({ body: await fs.readFile(file), contentType });
  };
}

// the plus's ink inside the ring: its centre and its width and height, in
// CSS px from the ring's centre. Compare with the same clip with the
// plus hidden so antialiased pixels from the ring cannot count as ink.
async function plusInk(page, sw) {
  const b = await sw.boundingBox();
  const x = Math.floor(b.x) - 2, y = Math.floor(b.y) - 2;
  const clip = { x, y, width: Math.ceil(b.x + b.width) + 2 - x, height: Math.ceil(b.y + b.height) + 2 - y };
  const png = (await page.screenshot({ clip, animations: "disabled" })).toString("base64");
  const ringPNG = (await page.screenshot({
    clip, animations: "disabled", style: "#accentPick .swatch.own path { visibility: hidden !important; }",
  })).toString("base64");
  const groundPNG = (await page.screenshot({
    clip, animations: "disabled", style: "#accentPick .swatch.own { visibility: hidden !important; }",
  })).toString("base64");
  return page.evaluate(async ({ png, ringPNG, groundPNG, clip, b }) => {
    const pixels = async (source) => {
      const image = new Image();
      image.src = "data:image/png;base64," + source;
      await image.decode();
      const canvas = document.createElement("canvas");
      canvas.width = image.width;
      canvas.height = image.height;
      const context = canvas.getContext("2d");
      context.drawImage(image, 0, 0);
      return context.getImageData(0, 0, canvas.width, canvas.height);
    };
    const { data: all, width, height } = await pixels(png);
    const { data: ring } = await pixels(ringPNG);
    const { data: ground } = await pixels(groundPNG);
    const scaleX = width / clip.width, scaleY = height / clip.height;
    const contrast = (data, i, other, j) =>
      Math.abs(data[i] - other[j]) + Math.abs(data[i + 1] - other[j + 1]) + Math.abs(data[i + 2] - other[j + 2]);
    let ringWeight = 0, ringX = 0, ringY = 0;
    let inkWeight = 0, inkX = 0, inkY = 0;
    let minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity;
    for (let py = 0; py < height; py++) for (let px = 0; px < width; px++) {
      const offset = (py * width + px) * 4;
      const edge = contrast(ring, offset, ground, offset);
      ringWeight += edge;
      ringX += edge * px;
      ringY += edge * py;
      const ink = contrast(all, offset, ring, offset);
      if (ink < 24) continue;
      inkWeight += ink;
      inkX += ink * px;
      inkY += ink * py;
      minX = Math.min(minX, px);
      maxX = Math.max(maxX, px);
      minY = Math.min(minY, py);
      maxY = Math.max(maxY, py);
    }
    if (!ringWeight || !inkWeight) return null;
    const circle = { x: (ringX / ringWeight + 0.5) / scaleX, y: (ringY / ringWeight + 0.5) / scaleY };
    return {
      x: (inkX / inkWeight - ringX / ringWeight) / scaleX,
      y: (inkY / inkWeight - ringY / ringWeight) / scaleY,
      w: (maxX - minX + 1) / scaleX,
      h: (maxY - minY + 1) / scaleY,
      circleOffset: { x: circle.x - (b.x + b.width / 2 - clip.x), y: circle.y - (b.y + b.height / 2 - clip.y) },
    };
  }, { png, ringPNG, groundPNG, clip, b });
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the own colour's plus sits at its circle's centre", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh"]) for (const theme of ["light", "dark"]) for (const scale of [1, 1.5, 2, 3]) {
      await t.test(`${lang} ${theme} ${scale}x`, async (st) => {
        const ctx = await browser.newContext({ viewport: { width: 1000, height: 800 }, deviceScaleFactor: scale, reducedMotion: "reduce", colorScheme: theme });
        st.after(() => ctx.close());
        const page = await ctx.newPage();
        page.setDefaultTimeout(15000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", serve(lang, theme));
        await watchSettingsReads(page);
        await page.goto("http://magpie.test/?view=settings");
        // Settings is drawn on the first reads and again once load()'s
        // settings read is in: a swatch measured before then can be the
        // one replaced, and its boundingBox reads null (#9077)
        await settingsDrawn(page);
        const sw = page.locator("#accentPick .swatch.own");
        await sw.waitFor();
        await page.mouse.move(0, 0);
        // the own swatch is the presets' size and round
        const sizes = await page.evaluate(() => [...document.querySelectorAll("#accentPick .swatch")].map((e) => { const r = e.getBoundingClientRect(); return [r.width, r.height, getComputedStyle(e).borderRadius]; }));
        for (const s of sizes) assert.deepEqual(s, sizes[0], "every swatch is one size and round: " + JSON.stringify(sizes));
        const ink = await plusInk(page, sw);
        assert(ink, "a plus is drawn in the ring");
        assert(Math.abs(ink.x) <= 0.5 && Math.abs(ink.y) <= 0.5, `the plus's ink is centred: ${JSON.stringify(ink)}`);
        assert(Math.abs(ink.w - ink.h) <= 0.75, `the plus is as wide as it is tall: ${JSON.stringify(ink)}`);
        assert.deepEqual(errors, []);
      });
    }
  });
}
