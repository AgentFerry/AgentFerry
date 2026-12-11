// The conversation sheet shows what the file kept: the typed words, the
// text sent to the model, a source cut apart from a cut made while reading,
// a file the tool named, and fields the reader did not know. The Health
// dialog sets fidelity, which the next read uses.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const last = new Date(Date.now() - 5 * 60e3).toISOString();
const session = { agent: "claude", id: "c-1", title: "Rename foo", last, transcript: true };
const project = {
  cwd: "/work/app", name: "app", sessions: 1,
  agents: [{ agent: "claude", name: "Claude", icon: "claude", count: 1, latest: session, recent: [session] }],
  latest: session, recent: [session],
};
const parts = [
  {
    role: "user", kind: "text", raw: "rename foo", text: "rename foo\n<rules>be brief</rules>",
    parent: "m-0",
  },
  {
    role: "assistant", kind: "tool_use", name: "read", text: "read a.go",
    source_cut: 12, cut: 4, file_raw: "/work/app/a.go", file_rel: "a.go", file_start: 3, file_end: 9,
    extra: "{\"caller\":\"plugin\"}",
  },
  { role: "assistant", kind: "unknown", text: "widget", extra: "{\"weather\":\"rain\"}" },
  { role: "user", kind: "image", text: "[image]", placeholder: true },
  { role: "user", kind: "image", text: "[image]", hash: "abcdef1234567890" },
];

function files(route, url) {
  const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
  const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
  return fs.readFile(file).then(
    (body) => route.fulfill({ body, contentType }),
    () => route.fulfill({ status: 404, body: "" }),
  );
}

test("conversation sheet shows the file's own marks", async (t) => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await (await browser.newContext({ viewport: { width: 1100, height: 800 }, reducedMotion: "reduce" })).newPage();
  page.setDefaultTimeout(8000);
  page.setDefaultNavigationTimeout(60000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/*", (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"en",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang: "en", theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/projects") return json({ projects: [project], home: "/Users/me", looks: { claude: { name: "Claude", icon: "claude" } }, targets: [], reads: { asked: true } });
    if (url.pathname === "/api/sessions/transcript") return json({
      parts, turns: 1,
      report: { messages: 2, events: 3, tool_calls: 1, images: 2, unknown: 1, source_cuts: 1, file_refs: 1, failed: 0 },
    });
    if (url.pathname.startsWith("/api/")) return json({});
    return files(route, url);
  });
  await page.goto("http://agentferry.test/?view=projects");
  await page.locator(".pj-row .fold").click();
  await page.locator('.pj-sess .sess-view', { hasText: "Show conversation" }).click();
  const sheet = page.locator(".sess-sheet");
  await sheet.waitFor();
  const text = await sheet.innerText();
  assert.match(text, /rename foo/);
  assert.match(text, /Sent to the model/);
  assert.match(text, /be brief/);
  assert.match(text, /Continues from m-0/);
  assert.match(text, /The source file left 12 characters out/);
  assert.match(text, /4 more characters not shown/);
  assert.match(text, /File a\.go:3-9 \(\/work\/app\/a\.go\)/);
  assert.match(text, /Unrecognized fields kept/);
  assert.match(text, /unknown/i);
  assert.match(text, /Image named, bytes not kept/);
  assert.match(text, /Image addressed by hash abcdef123456/);
  assert.match(text, /1 cut by the source/);
  assert.match(text, /1 file references/);
  assert.deepEqual(errors, []);
});

test("health dialog sets fidelity and starts with privacy on", async (t) => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await (await browser.newContext({ viewport: { width: 1100, height: 800 }, reducedMotion: "reduce" })).newPage();
  page.setDefaultTimeout(8000);
  page.setDefaultNavigationTimeout(60000);
  const errors = [];
  const posts = [];
  let prefs = { fidelity: 2, privacy: true };
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/*", (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"en",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang: "en", theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/sessions/manage") return json({
      agents: [{ agent: "claude", name: "Claude Code", icon: "claudecode", count: 1 }],
      agent: "claude", terminal: false, trash: [], sessions: [session],
    });
    if (url.pathname === "/api/sessions/health") {
      if (url.searchParams.get("fresh") !== "1") return json({ error: "health was not a fresh scan" });
      return json({ files: 4, readable: 3, failed: 0, unrecognized: 1, agents: [{ agent: "claude", files: 4, readable: 3, unrecognized: 1, roots: ["/tmp/claude"] }] });
    }
    if (url.pathname === "/api/sessions/scan-prefs" && route.request().method() === "POST") {
      prefs = route.request().postDataJSON();
      posts.push(prefs);
      return json(prefs);
    }
    if (url.pathname === "/api/sessions/scan-prefs") return json(prefs);
    if (url.pathname.startsWith("/api/")) return json({});
    return files(route, url);
  });
  await page.goto("http://agentferry.test/?view=sessions");
  await page.locator("button", { hasText: "Health" }).click();
  await page.locator(".lib-confirm", { hasText: "1 unrecognized" }).waitFor();
  await page.getByText("Attachment privacy on").waitFor();
  await page.getByRole("button", { name: "Fidelity 2" }).click();
  await page.getByRole("button", { name: "Fidelity 3" }).waitFor();
  assert.equal(posts.at(-1).fidelity, 3);
  assert.equal(posts.at(-1).privacy, true);
  assert.deepEqual(errors, []);
});

test("project row stops syncing both ways", async (t) => {
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await (await browser.newContext({ viewport: { width: 1100, height: 800 }, reducedMotion: "reduce" })).newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  const posts = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const out = { ...session, arrow: "out" };
  const inn = { agent: "kimi", id: "k-1", title: "Copied", last, transcript: true, arrow: "in" };
  const both = {
    ...project,
    sessions: 2,
    fidelity: 2, bytes: 2048,
    latest: out, recent: [out, inn],
    agents: [
      { agent: "claude", name: "Claude", icon: "claude", count: 1, latest: out, recent: [out] },
      { agent: "kimi", name: "Kimi", icon: "generic", count: 1, latest: inn, recent: [inn] },
    ],
    fork: { id: "m1", from: "claude", to: "kimi", bidirectional: true, at: last },
  };
  await page.route("**/*", (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"en",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang: "en", theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/projects") return json({
      projects: [both], home: "/Users/me",
      looks: { claude: { name: "Claude", icon: "claude" }, kimi: { name: "Kimi", icon: "generic" } },
      targets: [], reads: { asked: true },
    });
    if (url.pathname === "/api/projects/switch" && route.request().method() === "POST") {
      posts.push(route.request().postDataJSON());
      return json({ steps: [] });
    }
    if (url.pathname.startsWith("/api/")) return json({});
    return files(route, url);
  });
  await page.goto("http://agentferry.test/?view=projects");
  await page.getByText("↔ Both ways, from Claude to Kimi").waitFor();
  await page.getByRole("button", { name: /L2/ }).waitFor();
  await page.locator(".pj-row .fold").click();
  await page.locator(".pj-arrow", { hasText: "→" }).waitFor();
  await page.locator(".pj-arrow", { hasText: "←" }).waitFor();
  const titles = await page.locator(".pj-arrow").evaluateAll((els) => els.map((e) => e.getAttribute("title")));
  assert.ok(titles.some((t) => /Synced to Kimi/.test(t)), titles.join(" | "));
  assert.ok(titles.some((t) => /Came from Claude/.test(t)), titles.join(" | "));
  assert.match(await page.locator(".pj-level").getAttribute("title"), /Estimated size/);
  await page.getByRole("button", { name: "Stop syncing both ways" }).click();
  assert.equal(posts.length, 1);
  assert.equal(posts[0].leave, true);
  assert.equal(posts[0].from, "claude");
  assert.equal(posts[0].to, "kimi");
  assert.deepEqual(errors, []);
});
