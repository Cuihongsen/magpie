// Run with Node's test runner and Playwright on the module path; see README.md.
// The sidebar's plugin pages (0lVeer on X): a tab pressed on its grip and
// moved at once is dragged to its place, as the grip says (the owner: a press
// held 400ms first never started for them), and the order is kept
// (plugin-pages/arrange); a click opens the page and moves nothing. The API
// is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const entry = (name) => ({ spec: "/x/" + name, name, key: "plugin-" + name, title: name, reads: [], url: `/_magpie/plugin/${"a".repeat(32)}/${name}.html` });
const names = ["alpha", "beta", "gamma"];

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(`${engine}: a plugin tab dragged by its grip moves and the order is kept`, { timeout: 120000 }, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const context = await browser.newContext({ viewport: { width: 1100, height: 700 }, reducedMotion: "reduce" });
    const page = await context.newPage();
    page.setDefaultTimeout(8000);
    page.setDefaultNavigationTimeout(60000);
    const posts = [];
    let order = [];
    await page.route("**/*", async (route) => {
      const url = new URL(route.request().url());
      const json = (data) => route.fulfill({ json: data });
      if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"en",theme:"light",web:false};` });
      if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
      if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang: "en", theme: "light" } });
      if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true }, plugins: [] });
      if (url.pathname === "/api/groups") return json({ groups: [], pools: [] });
      if (url.pathname === "/api/plugin-pages/arrange") { const b = route.request().postDataJSON(); posts.push(b.order); order = b.order; return json({}); }
      if (url.pathname === "/api/plugin-pages") return json(names.map(entry).sort((a, b) => (order.indexOf(a.key) + 1 || 9) - (order.indexOf(b.key) + 1 || 9)));
      if (url.pathname === "/api/plugin-panels") return json([]);
      if (url.pathname.startsWith("/api/") || url.pathname.startsWith("/_magpie/")) return json({});
      if (url.host !== "magpie.test") return route.fulfill({ status: 404, body: "" });
      const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
      const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
      try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
    });
    await page.goto("http://magpie.test/");
    const tabs = page.locator("#nav button[data-plugin-page]");
    await tabs.nth(2).waitFor({ state: "attached" });
    const keys = () => tabs.evaluateAll((l) => l.map((b) => b.dataset.view.replace("plugin-", "")));
    assert.deepEqual(await keys(), names);

    // the sidebar can scroll past the Plugins group at 700px tall; bring all
    // three plugin tabs above .side-foot before clicking or dragging (#10812)
    await tabs.nth(2).scrollIntoViewIfNeeded();

    // a click opens the page and moves nothing
    await tabs.nth(1).click();
    await page.waitForFunction(() => document.querySelector('#nav button[data-view="plugin-beta"]').classList.contains("on"));
    assert.deepEqual(await keys(), names);
    assert.deepEqual(posts, []);

    // pressed on the grip (where it is drawn, in the row's left margin) and
    // moved at once, below the last
    const source = await tabs.first().boundingBox();
    const target = await tabs.nth(2).boundingBox();
    const drag = () => engine === "webkit"
      ? tabs.first().evaluate((button) => {
        const start = button.getBoundingClientRect();
        const end = document.querySelector('#nav button[data-view="plugin-gamma"]').getBoundingClientRect();
        let captured = 0;
        button.setPointerCapture = (id) => { captured = id; };
        const event = (type, y, buttons) => new PointerEvent(type, {
          pointerId: 7, pointerType: "mouse", isPrimary: true, button: 0, buttons,
          clientX: start.left + 5, clientY: y, bubbles: true, cancelable: true,
        });
        const bottom = end.top + end.height / 2 + 6;
        button.dispatchEvent(event("pointerdown", start.top + start.height / 2, 1));
        button.dispatchEvent(event("pointermove", bottom, 1));
        button.dispatchEvent(event("pointerup", bottom, 0));
        button.click();
        delete button.setPointerCapture;
        return captured;
      }).then((captured) => assert.equal(captured, 7, "the drag captured its pointer"))
      : tabs.first().dragTo(tabs.nth(2), {
        sourcePosition: { x: 5, y: source.height / 2 },
        targetPosition: { x: 5, y: target.height / 2 + 6 },
      });
    await Promise.all([
      page.waitForResponse((response) => new URL(response.url()).pathname === "/api/plugin-pages/arrange" && response.ok()),
      drag(),
    ]);
    await page.waitForFunction(() => !document.querySelector("#nav.sorting"));
    assert.deepEqual(await keys(), ["beta", "gamma", "alpha"]);
    assert.deepEqual(posts, [["plugin-beta", "plugin-gamma", "plugin-alpha"]]);
    assert.equal(await page.evaluate(() => document.querySelector('#nav button[data-view="plugin-alpha"]').classList.contains("on")), false, "the drop is not a click");

    // a reload lists them as kept
    await page.reload();
    await tabs.nth(2).waitFor({ state: "attached" });
    assert.deepEqual(await keys(), ["beta", "gamma", "alpha"]);
  });
}
