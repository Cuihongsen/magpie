// Run with Node's test runner and Playwright on the module path; see README.md.
// somls on #580: GUI版可否增加轻量模式，关闭面板退出webview，减少资源占用.
// Settings → General has a Lightweight mode row, off for a user who never
// chose (the owner, 10-21: "太卡" on by default): On and Off are saved as lightweight false and true, the click
// moving nothing; the page saved again elsewhere keeps the choice, or
// leaves it unchosen; a browser's page (web) has no window
// to let go and shows no such row. In English and Chinese, with the API faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { watchSettingsReads, settingsDrawn, reach } = require("./reader.cjs");

const assets = path.resolve(__dirname, "../assets");
const words = {
  en: { name: "Lightweight mode", sub: "A closed window frees about 100 MB after a minute; the gateway and tasks keep running, only the page reloads", on: "On", off: "Off" },
  zh: { name: "轻量模式", sub: "窗口关闭一分钟后释放约 100 MB；网关和后台任务照常运行，只重新加载页面", on: "开启", off: "关闭" },
};

function serve(lang, web, posted, st) {
  const settings = () => ({ lang, theme: "light", searchVendors: [], searchAPIs: [], ...st });
  return async (r) => {
    const url = new URL(r.request().url());
    const json = (data, status = 200) => r.fulfill({ status, json: data });
    if (url.pathname === "/boot.js") return r.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:${web}};` });
    if (url.pathname === "/wails/runtime.js") return r.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: settings() });
    if (url.pathname === "/api/settings") {
      if (r.request().method() === "POST") {
        const b = JSON.parse(r.request().postData());
        posted.push(b);
        Object.assign(st, b);
      }
      return json(settings());
    }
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

async function open(engine, lang, web, posted, st, t) {
  const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
  t.after(() => browser.close());
  const page = await (await browser.newContext({ viewport: { width: 900, height: 1200 } })).newPage();
  page.setDefaultTimeout(5000);
  page.setDefaultNavigationTimeout(60000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/*", serve(lang, web, posted, st));
  await watchSettingsReads(page);
  await page.goto("http://magpie.test/?view=settings&tab=general");
  await settingsDrawn(page); // rows found are the ones that stay (#1659)
  await page.locator("#setPage-general .row.pref").first().waitFor();
  return { page, errors };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of ["en", "zh"]) {
    const w = words[lang];
    test(`${engine} ${lang}: lightweight mode is turned on and off in Settings → General`, async (t) => {
      const posted = [], st = {};
      const { page, errors } = await open(engine, lang, false, posted, st, t);
      const row = page.locator("#lightweightRow");
      await row.waitFor();
      assert.equal(await row.locator(".name").innerText(), w.name);
      assert.equal(await row.locator(".sub").innerText(), w.sub);
      const opt = (name) => row.locator("#lightweightSegs .opt", { hasText: name });
      assert.equal(await row.locator("#lightweightSegs .opt.on").innerText(), w.off, "off for a user who never chose");
      // wheeled into sight, as a reader does, before the scroll is recorded:
      // rows added above (Routing savings among them) took it past the
      // window's foot (y 1339 of 1200), and a scrollIntoView from the test
      // was back at 0 half a second later
      await reach(page, row.locator("#lightweightSegs"));
      const where = () => page.evaluate(() => [scrollX, scrollY, document.scrollingElement.scrollTop, ...[...document.querySelectorAll("*")].filter((e) => e.scrollTop).map((e) => e.scrollTop)]);
      const click = async (loc) => {
        await page.waitForFunction(() => prefsBusy === 0);
        await reach(page, loc);
        const before = await where();
        const saved = page.waitForResponse((response) => new URL(response.url()).pathname === "/api/settings" && response.request().method() === "POST");
        await loc.click();
        await saved;
        await page.waitForFunction(() => prefsBusy === 0);
        assert.deepEqual(await where(), before, "saving moved the page");
      };
      const changeTray = () => click(page.locator("#traySegs .opt:not(.on)").first());
      // another setting saved while it was never chosen leaves it unchosen,
      // so the default goes on applying
      await changeTray();
      assert.equal("lightweight" in posted.at(-1), false, `another setting's save chose it: ${JSON.stringify(posted.at(-1))}`);
      await click(opt(w.on));
      assert.equal(posted.at(-1)?.lightweight, true, `posted ${JSON.stringify(posted)}`);
      assert.equal(st.lightweight, true);
      assert.equal(await row.locator("#lightweightSegs .opt.on").innerText(), w.on);
      // another setting saved keeps it on
      await changeTray();
      assert.equal(posted.at(-1).lightweight, true, "another setting's save turned it off");
      await click(opt(w.off));
      assert.equal(posted.at(-1).lightweight, false);
      // the row has no coloured stripe down its left
      const left = await row.evaluate((e) => getComputedStyle(e).borderLeftWidth);
      assert(parseFloat(left) <= 1, `left border ${left}`);
      assert.deepEqual(errors, []);
    });

    test(`${engine} ${lang}: a browser's page has no lightweight mode`, async (t) => {
      const { page, errors } = await open(engine, lang, true, [], {}, t);
      assert.equal(await page.locator("#lightweightRow").isHidden(), true);
      assert.deepEqual(errors, []);
    });
  }
}
