// The Sessions page must draw its rows after the list loads. A function
// named view inside the sessions plugin used to hide the page name, so
// load() skipped draw() and the page stayed on its skeletons.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const last = new Date(Date.now() - 5 * 60e3).toISOString();
const sessions = [{
  agent: "pi", id: "p-1", cwd: "/work/pi", title: "Rename foo",
  start: last, last, models: [], size: 4096, messages: 6, deletable: true, transcript: true,
}];

function serve() {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"en",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang: "en", theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/sessions/manage") return json({ agents: [{ agent: "pi", count: 1, deletable: true, name: "Pi", icon: "pi" }], agent: "pi", sessions, terminal: false, trash: [], trashDir: "~/trash", reads: { asked: true } });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try {
      await route.fulfill({ body: await fs.readFile(file), contentType });
    } catch {
      await route.fulfill({ status: 404, body: "" });
    }
  };
}

test("chromium: Sessions from the sidebar draws its rows", async (t) => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await (await browser.newContext({ viewport: { width: 1100, height: 800 }, reducedMotion: "reduce" })).newPage();
  page.setDefaultTimeout(8000);
  page.setDefaultNavigationTimeout(60000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/*", serve());
  await page.goto("http://agentferry.test/?view=projects");
  await page.locator("#nav").getByRole("button", { name: "Sessions", exact: true }).click();
  const row = page.locator('#view-sessions .row.sm-sess[data-id="p-1"]');
  await row.waitFor();
  await row.getByText("Rename foo").waitFor();
  assert.equal(await page.locator("#view-sessions").isVisible(), true);
  assert.equal(await page.locator("#pageTitle").innerText(), "Sessions");
  assert.equal(await page.locator("#view-sessions.loading").count(), 0, "the page left its loading state");
  assert.equal(await page.locator("#view-sessions .skeleton").count(), 0, "skeletons were replaced");
  assert.deepEqual(errors, []);
});
