// Run with Node's test runner and Playwright on the module path; see README.md.
// Usage → Overview says what the period's calls would have cost at each
// model maker's own list price, beside what they cost at the prices in
// effect, and what that saved (/api/usage/official), with each model's part
// of it behind a disclosure. A period with nothing priced that way says so
// rather than a figure. Every language, both engines, a wide window and a
// phone's width; no backend, the API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const tot = (calls, input, output, cost, unpriced = 0) => ({ calls, errors: 0, input, output, cache_read: 0, cache_write: 0, reasoning: 0, cost, unpriced });
const USAGE = {
  ...tot(2, 2000000, 100000, 0.22, 1), bucket: "day", path: "~/.config/magpie/usage.jsonl",
  series: [{ label: "Mon", input: 2000000, output: 100000, calls: 2, cost: 0.22 }],
  agents: [{ id: "codex", name: "Codex", icon: "generic", ...tot(2, 2000000, 100000, 0.22, 1) }],
  models: [{ id: "relay/deepseek-v4-flash", provider: "relay", model: "deepseek-v4-flash", name: "deepseek-v4-flash", sub: "Relay", ...tot(2, 2000000, 100000, 0.22, 1) }],
  accounts: [], callerKeys: [], providers: [],
};
// $0.15 in and $0.60 out at DeepSeek's own list price, $0.29 more than the
// relay's $0.22: 57% less
const OFFICIAL = {
  period: "30d", actual: 0.22, official: 0.51, calls: 2, unpriced: 1,
  models: [{ model: "deepseek-v4-flash", calls: 2, input: 2000000, output: 100000, cache_read: 0, cache_write: 0, actual: 0.22, official: 0.51 }],
};

function server(lang, data) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (body) => route.fulfill({ json: body });
    const settings = { lang, theme: "light", currency: "usd" };
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], clients: [], profiles: [], settings, fx: { rate: 7.2, at: new Date().toISOString() } });
    if (url.pathname === "/api/settings") return json(settings);
    if (url.pathname === "/api/usage") return json(data.usage);
    if (url.pathname === "/api/usage/official") return json(data.official);
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/usage/quotas/history") return json([]);
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], models: [], gateway: { running: true } });
    if (url.pathname === "/api/sessions") return json({ sessions: [], dirs: [] });
    if (url.pathname === "/api/sessions/stats") return json({ from: "", to: "", days: [], agents: {} });
    if (url.pathname === "/api/groups") return json({ groups: [], models: [] });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    const body = await fs.readFile(file).catch(() => null);
    await (body ? route.fulfill({ body, contentType }) : route.fulfill({ status: 404, body: "" }));
  };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": the Overview says what the period would have cost at official prices", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) {
      for (const width of [900, 420]) {
        await t.test(`${lang} ${width}px`, async () => {
          const errors = [], data = { usage: USAGE, official: OFFICIAL };
          const ctx = await browser.newContext({ viewport: { width, height: 800 }, reducedMotion: "reduce" });
          t.after(() => ctx.close());
          const p = await ctx.newPage();
          p.setDefaultTimeout(5000);
          p.setDefaultNavigationTimeout(60000);
          p.on("pageerror", (e) => errors.push(e.message));
          await p.route("**/*", server(lang, data));
          await p.goto("http://magpie.test/?view=usage");
          const box = p.locator("#usageOfficial");
          await box.locator("b").waitFor({ timeout: 20000 });
          const said = (await box.textContent()).replace(/\s+/g, " ");
          assert.ok(said.includes("$0.510"), "the official sum: " + said);
          assert.ok(said.includes("$0.220"), "what was spent: " + said);
          assert.ok(said.includes("$0.290"), "what was saved: " + said);
          assert.ok(said.includes("57%"), "how much less: " + said);
          assert.equal(await box.locator("table").isVisible(), false, "the models are folded away until asked");
          await box.locator("summary").click();
          const row = box.locator("table tr", { hasText: "deepseek-v4-flash" });
          assert.equal(await row.count(), 1);
          const cells = (await row.textContent()).replace(/\s+/g, " ").trim();
          assert.ok(cells.includes("$0.510") && cells.includes("$0.220"), cells);
          assert.equal(await p.evaluate(() => document.documentElement.scrollWidth), await p.evaluate(() => document.documentElement.clientWidth), "no sideways scroll");

          // nothing priced that way: the box says so, not a figure
          data.official = { period: "30d", actual: 0, official: 0, calls: 0, unpriced: 0, models: [] };
          await p.reload();
          await box.locator("b").waitFor({ timeout: 20000 });
          assert.equal(await box.locator("table").count(), 0);
          assert.ok((await box.textContent()).includes("$0.000"));
          assert.deepEqual(errors, []);
        });
      }
    }
  });
}
