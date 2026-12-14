// After a ferry the Projects page filters to the target agent and reloads.
// Switching to another tab and back must still show the list. A project row
// with no latest session used to throw while drawing, and a load that
// finished on another tab left the page blank when it was opened again.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const last = new Date(Date.now() - 5 * 60e3).toISOString();
const session = { agent: "claude", id: "c-1", title: "Rename foo", last, transcript: true, carry: [] };
const good = {
  cwd: "/work/app", name: "app", sessions: 1,
  agents: [{ agent: "claude", name: "Claude", icon: "claude", count: 1, latest: session, recent: [session] }],
  latest: session, recent: [session],
};
const bare = { cwd: "/work/bare", name: "bare", sessions: 0, agents: null, latest: null, recent: null };

function serve(delaySecond) {
  let hits = 0;
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"en",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang: "en", theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/projects") {
      hits++;
      if (hits > 1 && delaySecond) await new Promise((r) => setTimeout(r, delaySecond));
      const projects = hits > 1 ? [good, bare] : [good];
      return json({
        projects, home: "/Users/me",
        looks: { claude: { name: "Claude", icon: "claude" }, agy: { name: "Antigravity CLI", icon: "generic" } },
        targets: [
          { agent: "agy", name: "Antigravity CLI", icon: "generic", project: true, talk: false },
          { agent: "kimi", name: "Kimi Code", icon: "generic", project: true, talk: false, mark: true },
        ],
        reads: { asked: true },
      });
    }
    if (url.pathname === "/api/projects/switch") {
      const to = url.searchParams.get("to") || "";
      const toName = to === "kimi" ? "Kimi Code" : "Antigravity CLI";
      return json({ from: "claude", to, fromName: "Claude Code", toName, items: [] });
    }
    if (url.pathname === "/api/sessions/health") return json({ files: 1, readable: 1, unrecognized: 0, agents: [{ agent: "claude", roots: ["/tmp/claude"] }] });
    if (url.pathname === "/api/sessions/progress") return json({ files: 1, done: 1 });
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

test("Projects stays drawn after a tab switch", async (t) => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await (await browser.newContext({ viewport: { width: 1100, height: 800 }, reducedMotion: "reduce" })).newPage();
  page.setDefaultTimeout(8000);
  page.setDefaultNavigationTimeout(60000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/*", serve(0));
  await page.goto("http://agentferry.test/?view=projects");
  await page.locator(".pj-row").waitFor();
  await page.locator('#nav button[data-view="sessions"]').click();
  await page.locator("#view-sessions").waitFor({ state: "visible" });
  await page.locator('#nav button[data-view="projects"]').click();
  await page.locator("#view-projects").waitFor({ state: "visible" });
  const text = (await page.locator("#view-projects").innerText()).trim();
  assert.notEqual(text, "", "Projects was blank");
  assert.match(text, /app/);
  assert.match(text, /bare/);
  assert.deepEqual(errors, []);

  await page.locator(".pj-ferry").first().click();
  await page.locator(".pm-item", { hasText: "Antigravity CLI" }).click();
  const ask = page.locator(".pj-ferry-ask");
  await ask.waitFor();
  const hint = ask.locator(".hint");
  assert.match(await hint.innerText(), /will not say the project came from Claude Code/);
  await ask.locator(".pj-switch-mode").selectOption("copy");
  assert.equal(await hint.isHidden(), true);
  await page.locator(".pj-ferry-ask button.text").click();

  await page.locator(".pj-ferry").first().click();
  await page.locator(".pm-item", { hasText: "Kimi Code" }).click();
  await ask.waitFor();
  assert.equal(await hint.isHidden(), true);
  assert.deepEqual(errors, []);
});
