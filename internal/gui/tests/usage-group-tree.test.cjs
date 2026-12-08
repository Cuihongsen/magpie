// Run with Node's test runner and Playwright on the module path; see README.md.
// Usage → Routing group usage draws the period's calls as the routing paths
// they took: a group handed into is a step in under the group that handed
// into it, its figures that branch's, and the totals count each request
// once (/api/usage/group-tree). A folded branch hides its groups, and a
// period with none says so. Every language, both engines, a wide window
// and a phone's width; no backend, the API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const tot = (calls, input, output, cost, unpriced = 0) => ({ calls, errors: 0, input, output, cache_read: 0, cache_write: 0, reasoning: 0, cost, unpriced });
const USAGE = {
  ...tot(12, 7_000_000, 500_000, 7), period: "30d", bucket: "day", path: "~/.config/magpie/usage.jsonl",
  series: [{ label: "Mon", input: 7_000_000, output: 500_000, calls: 12, cost: 7 }],
  agents: [{ id: "codex", name: "Codex", icon: "generic", ...tot(12, 7_000_000, 500_000, 7) }],
  models: [{ id: "cheap/m-cheap", provider: "cheap", model: "m-cheap", name: "m-cheap", sub: "cheap", ...tot(12, 7_000_000, 500_000, 7) }],
  routingGroups: [
    { id: "outer", name: "Outer", ...tot(8, 4_200_000, 260_000, 4.4) },
    { id: "inner", name: "Inner", ...tot(6, 3_000_000, 150_000, 3) },
    { id: "solo", name: "Solo", ...tot(4, 2_000_000, 200_000, 2) },
  ],
  accounts: [], callerKeys: [], providers: [],
};
// outer handed 6 of its 8 calls into inner; the 2 others its own members
// answered; solo took 4 itself. 12 calls all told, 3 groups.
const TREE = {
  period: "30d",
  totals: tot(12, 7_000_000, 500_000, 7),
  roots: [
    {
      id: "outer", name: "Outer", ...tot(8, 4_200_000, 260_000, 4.4), own: 2,
      children: [{ id: "inner", name: "Inner", ...tot(6, 3_000_000, 150_000, 3), own: 6, inside: ["outer"] }],
    },
    { id: "solo", name: "Solo", ...tot(4, 2_000_000, 200_000, 2), own: 4 },
  ],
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
    if (url.pathname === "/api/usage/group-tree") return json(data.tree);
    if (url.pathname === "/api/usage/official") return json({ period: "30d", actual: 0, official: 0, calls: 0, unpriced: 0, models: [] });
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
  test(engine + ": the routing groups are drawn as the paths the calls took", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) {
      for (const width of [900, 420]) {
        await t.test(`${lang} ${width}px`, async () => {
          const errors = [], data = { usage: USAGE, tree: TREE };
          const ctx = await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" });
          t.after(() => ctx.close());
          const p = await ctx.newPage();
          p.setDefaultTimeout(5000);
          p.setDefaultNavigationTimeout(60000);
          p.on("pageerror", (e) => errors.push(e.message));
          await p.route("**/*", server(lang, data));
          await p.goto("http://magpie.test/?view=usage");
          await p.locator("#usageTab button[data-seg=groups]").click();
          const rows = p.locator("#usageGroupList .grp-node");
          await rows.first().waitFor({ timeout: 20000 });
          assert.equal(await rows.count(), 3, "outer, the inner it handed into, and solo");
          const shapes = await rows.evaluateAll((rs) => rs.map((r) => ({ id: r.dataset.id, depth: r.dataset.depth, hidden: r.hidden })));
          assert.deepEqual(shapes, [
            { id: "outer", depth: "0", hidden: false },
            { id: "inner", depth: "1", hidden: false },
            { id: "solo", depth: "0", hidden: false },
          ]);
          // the totals count each request once: 8 + 4, not 8 + 6 + 4
          const stats = (await p.locator("#usageGroupStats").textContent()).replace(/\s+/g, " ");
          assert.ok(stats.includes("12"), "calls once: " + stats);
          assert.ok(stats.includes("3"), "three groups: " + stats);
          // the share bar counts the roots alone, so inner is in none of its keys
          assert.equal(await p.locator("#usageGroupMix .grp-mix-key").count(), 2);
          // the note says what a parent's figures hold
          const note = p.locator("#usageGroupNestNote");
          assert.equal(await note.isVisible(), true);
          assert.ok((await note.textContent()).trim().length > 0);
          // a folded branch hides the groups inside it, and opens again
          const fold = p.locator('#usageGroupList .grp-node[data-id="outer"] .grp-fold');
          assert.equal(await fold.getAttribute("aria-expanded"), "true");
          await fold.click();
          assert.equal(await p.locator('#usageGroupList .grp-node[data-id="inner"]').isHidden(), true);
          assert.equal(await fold.getAttribute("aria-expanded"), "false");
          await fold.click();
          assert.equal(await p.locator('#usageGroupList .grp-node[data-id="inner"]').isVisible(), true);
          assert.equal(await p.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 0, "no sideways scroll");

          // a period with no group used says so, and has no note to make
          data.tree = { period: "30d", totals: tot(0, 0, 0, 0), roots: [] };
          await p.reload();
          await p.locator("#usageTab button[data-seg=groups]").click();
          await p.locator("#usageGroupList .none").waitFor({ timeout: 20000 });
          assert.equal(await p.locator("#usageGroupList .grp-node").count(), 0);
          assert.equal(await p.locator("#usageGroupNestNote").isHidden(), true);
          assert.deepEqual(errors, []);
        });
      }
    }
  });
}
