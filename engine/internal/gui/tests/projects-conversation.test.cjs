// Show conversation on a project stays on Projects and opens the conversation
// sheet there. It used to call the Sessions page's reveal, which hid Projects
// and then opened the sheet while that page's list was still empty.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const last = new Date(Date.now() - 5 * 60e3).toISOString();
const session = {
  agent: "claude", id: "c-1", title: "Rename foo", last, transcript: true,
};
const unread = {
  agent: "agy", id: "a-1", title: "No file", last, transcript: false,
};
const project = {
  cwd: "/work/app", name: "app", sessions: 2,
  agents: [{ agent: "claude", name: "Claude", icon: "claude", count: 2, latest: session, recent: [session, unread] }],
  latest: session,
  recent: [session, unread],
};
const parts = [
  { role: "user", kind: "text", text: "Rename foo to bar" },
  { role: "assistant", kind: "thinking", text: "grep for it first" },
  { role: "assistant", kind: "text", text: "Renamed foo to bar in a.go." },
];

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
    if (url.pathname === "/api/projects") return json({ projects: [project], home: "/Users/me", looks: { claude: { name: "Claude", icon: "claude" }, agy: { name: "Agy", icon: "generic" } }, targets: [], reads: { asked: true } });
    if (url.pathname === "/api/sessions/health") return json({ files: 4, readable: 3, unrecognized: 1, scanned_at: "2026-12-11T00:00:00Z", agents: [{ agent: "claude", roots: ["/tmp/claude"] }] });
    if (url.pathname === "/api/sessions/transcript") return json({ parts, turns: 1 });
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

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium"])) {
  test(`${engine}: Show conversation stays on Projects`, async (t) => {
    const browser = await chromium.launch();
    t.after(() => browser.close());
    const page = await (await browser.newContext({ viewport: { width: 1100, height: 800 }, reducedMotion: "reduce" })).newPage();
    page.setDefaultTimeout(8000);
    page.setDefaultNavigationTimeout(60000);
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.route("**/*", serve());
    await page.goto("http://agentferry.test/?view=projects");
    await page.locator(".pj-scan").waitFor();
    assert.match(await page.locator(".pj-scan").innerText(), /1 folders/);
    assert.match(await page.locator(".pj-scan").innerText(), /1 unrecognized/);
    await page.locator(".pj-row .fold").click();
    const onProjects = () => page.locator("#view-projects").isVisible();
    assert.equal(await onProjects(), true);
    await page.locator('.pj-sess .sess-view', { hasText: "Show conversation" }).first().click();
    const sheet = page.locator(".sess-sheet");
    await sheet.waitFor();
    await sheet.getByText("Rename foo to bar").waitFor();
    await sheet.getByText("Renamed foo to bar in a.go.").waitFor();
    assert.equal(await onProjects(), true, "Projects stays visible under the sheet");
    assert.equal(await page.locator("#view-sessions").isHidden(), true, "Sessions was not opened");
    assert.equal(await page.locator("#pageTitle").innerText(), "Projects");
    const steps = sheet.locator("details.sess-steps");
    assert.equal(await steps.count(), 1);
    assert.equal(await steps.evaluate((e) => e.open), true, "thinking and tool steps start open");
    assert.equal(await steps.getByText("Thinking", { exact: true }).isVisible(), true);
    await sheet.locator(".bar .primary").click();
    await sheet.waitFor({ state: "detached" });
    assert.equal(await page.locator(".pj-row").count(), 1, "the project row is still there");

    await page.locator('.pj-sess .sess-view').nth(1).click();
    await sheet.waitFor();
    await sheet.getByText("This agent's conversation cannot be read yet").waitFor();
    assert.equal(await onProjects(), true);
    assert.equal(await page.locator("#view-sessions").isHidden(), true);
    assert.deepEqual(errors, []);
  });
}
