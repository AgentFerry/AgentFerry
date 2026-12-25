// node --test site/: shared plugin landing pages (/p/<spec> and
// /plugin?name=<spec>), path validation, canonical redirects, metadata
// rendering, auto-open deep links and CSP headers.
import { test, beforeEach } from "node:test";
import assert from "node:assert/strict";
import worker from "./worker.js";
import { validNPM, validGitHub, validPluginSpec, parsePluginPath, pluginPath, pluginURL, deepLink, page } from "./pluginpage.js";
import { d1 } from "./d1stub.mjs";

const REGISTRY = {
  version: 1,
  plugins: [
    {
      package: "@agentferry-community/opencode-zed-auth",
      name: "Zed",
      icon: "zed",
      community: true,
      summary: {
        en: "Claude, GPT, Gemini and Grok hosted by Zed.",
        zh: "用 Zed 订阅使用 Zed 托管的模型。",
      },
    },
    {
      package: "@agentferry-community/opencode-zen-free-auth",
      name: "OpenCode Zen Free",
      icon: "opencode",
      community: true,
      summary: { en: "OpenCode Zen free models." },
    },
    {
      package: "@agentferry-community/opencode-zcode-auth",
      name: "ZCode",
      icon: "zcode",
      community: true,
      summary: { en: "ZCode coding plan." },
    },
  ],
};

const TAGGED = {
  version: 1,
  generated: "2026-12-14T00:00:00Z",
  plugins: [
    {
      spec: "github:miaocell/agentferry-doubao-work-auth",
      repo: "miaocell/agentferry-doubao-work-auth",
      url: "https://github.com/miaocell/agentferry-doubao-work-auth",
      owner: "miaocell",
      name: "agentferry-doubao-work-auth",
      package: "agentferry-doubao-work-auth",
      version: "0.5.7",
      stars: 66,
      license: "MIT",
      description: "Use Doubao Work models in agentferry.",
      summary: { zh: "无需登录豆包客户端，把豆包工作订阅变成 agentferry 上的 9 个模型。" },
      icon: "https://avatars.githubusercontent.com/u/1?v=4",
    },
  ],
};

const cacheStore = new Map();
globalThis.caches = {
  default: {
    match: async (req) => (cacheStore.has(req.url) ? new Response(cacheStore.get(req.url)) : undefined),
    put: async (req, res) => void cacheStore.set(req.url, await res.text()),
  },
};

globalThis.fetch = async (u) => {
  u = String(u);
  if (u.endsWith("/registry.json")) return Response.json(REGISTRY);
  if (u.endsWith("/tagged.json")) return Response.json(TAGGED);
  return new Response("not found", { status: 404 });
};

const ctx = { waitUntil: (p) => p };

beforeEach(() => {
  cacheStore.clear();
});

test("pluginpage: validPluginSpec and parsePluginPath", () => {
  assert.equal(validNPM("opencode-acme-auth"), true);
  assert.equal(validNPM("@agentferry-community/opencode-zed-auth"), true);
  assert.equal(validNPM("OpenCode-Bad"), false);
  assert.equal(validNPM("opencode-foo@1.2.3"), false);

  assert.equal(validGitHub("github:miaocell/agentferry-doubao-work-auth"), true);
  assert.equal(validGitHub("github:Owner/My.Plugin_1"), true);
  assert.equal(validGitHub("github:owner/repo#main"), false);
  assert.equal(validGitHub("github:owner/repo.git"), false);
  assert.equal(validGitHub("github:owner/.."), false);
  assert.equal(validGitHub("github:../repo"), false);
  assert.equal(validGitHub("gitlab:owner/repo"), false);
  assert.equal(validGitHub("owner/repo"), false);

  assert.equal(validPluginSpec("opencode-acme-auth"), true);
  assert.equal(validPluginSpec("github:miaocell/agentferry-doubao-work-auth"), true);
  assert.equal(validPluginSpec("/tmp/local"), false);

  assert.deepEqual(parsePluginPath("/p/opencode-acme-auth"), { spec: "opencode-acme-auth", canonical: true });
  assert.deepEqual(parsePluginPath("/p/opencode-acme-auth/"), { spec: "opencode-acme-auth", canonical: false });
  assert.deepEqual(parsePluginPath("/p/@agentferry-community/opencode-zed-auth"), { spec: "@agentferry-community/opencode-zed-auth", canonical: true });
  assert.deepEqual(parsePluginPath("/p/%40agentferry-community%2Fopencode-zed-auth"), { spec: "@agentferry-community/opencode-zed-auth", canonical: false });
  assert.deepEqual(parsePluginPath("/p/github/miaocell/agentferry-doubao-work-auth"), { spec: "github:miaocell/agentferry-doubao-work-auth", canonical: true });
  assert.deepEqual(parsePluginPath("/p/github:miaocell/agentferry-doubao-work-auth"), { spec: "github:miaocell/agentferry-doubao-work-auth", canonical: false });
  assert.deepEqual(parsePluginPath("/p/github%3Amiaocell%2Fagentferry-doubao-work-auth"), { spec: "github:miaocell/agentferry-doubao-work-auth", canonical: false });

  for (const bad of [
    "/p/",
    "/p/a/b/c",
    "/p/github/owner",
    "/p/github/owner/repo/extra",
    "/p/github/owner/repo.git",
    "/p/github/owner/..",
    "/p/OpenCode-Bad",
    "/p/opencode-foo@1.2.3",
    "/p/%E0%A4%A",
  ]) {
    assert.equal(parsePluginPath(bad), null, bad);
  }

  assert.equal(pluginPath("@agentferry-community/opencode-zed-auth"), "/p/@agentferry-community/opencode-zed-auth");
  assert.equal(pluginPath("github:miaocell/agentferry-doubao-work-auth"), "/p/github/miaocell/agentferry-doubao-work-auth");
  assert.equal(pluginURL("github:miaocell/agentferry-doubao-work-auth"), "https://useagentferry.ai/p/github/miaocell/agentferry-doubao-work-auth");
  assert.equal(deepLink("github:miaocell/agentferry-doubao-work-auth"), "agentferry://plugin?name=github%3Amiaocell%2Fagentferry-doubao-work-auth");
});

test("pluginpage: /plugin?name= and non-canonical /p/ redirect 301 to canonical /p/", async () => {
  for (const [from, want] of [
    ["/plugin?name=@agentferry-community/opencode-zed-auth", "https://useagentferry.ai/p/@agentferry-community/opencode-zed-auth"],
    ["/plugin?name=github:miaocell/agentferry-doubao-work-auth&lang=zh", "https://useagentferry.ai/p/github/miaocell/agentferry-doubao-work-auth?lang=zh"],
    ["/p/github:miaocell/agentferry-doubao-work-auth", "https://useagentferry.ai/p/github/miaocell/agentferry-doubao-work-auth"],
    ["/p/opencode-acme-auth/", "https://useagentferry.ai/p/opencode-acme-auth"],
  ]) {
    const res = await worker.fetch(new Request("https://useagentferry.ai" + from), {}, ctx);
    assert.equal(res.status, 301, from);
    assert.equal(res.headers.get("Location"), want, from);
  }
  for (const bad of ["/plugin", "/plugin?name=github:owner/repo%23main", "/plugin?name=/etc/passwd", "/p/bad@1.0.0"]) {
    const res = await worker.fetch(new Request("https://useagentferry.ai" + bad), {}, ctx);
    assert.equal(res.status, 404, bad);
  }
});

test("pluginpage: renders GitHub-tagged plugin with metadata, auto-open deep link, CSP and Chinese copy", async () => {
  const db = d1();
  const today = new Date().toISOString().slice(0, 10);
  db.raw.exec("CREATE TABLE installs (device TEXT, plugin TEXT, day TEXT); CREATE TABLE likes (device TEXT, plugin TEXT);");
  db.raw.prepare("INSERT INTO installs VALUES (?, ?, ?)").run("d1", "github:miaocell/agentferry-doubao-work-auth", today);
  db.raw.prepare("INSERT INTO likes VALUES (?, ?)").run("d1", "github:miaocell/agentferry-doubao-work-auth");

  const res = await worker.fetch(
    new Request("https://useagentferry.ai/p/github/miaocell/agentferry-doubao-work-auth", { headers: { "Accept-Language": "zh-CN,zh;q=0.9" } }),
    { PLUGINS: db },
    ctx,
  );
  assert.equal(res.status, 200);
  const csp = res.headers.get("Content-Security-Policy") || "";
  const nonce = csp.match(/script-src 'nonce-([^']+)'/)?.[1];
  assert.ok(nonce, "CSP has script nonce");
  assert.match(res.headers.get("Cache-Control") || "", /no-transform/);
  const html = await res.text();
  assert.match(html, /<html lang="zh-CN">/);
  assert.ok(html.includes("agentferry-doubao-work-auth"));
  assert.ok(html.includes("无需登录豆包客户端，把豆包工作订阅变成 agentferry 上的 9 个模型。"));
  assert.ok(html.includes("miaocell"));
  assert.ok(html.includes("v0.5.7"));
  assert.ok(html.includes(">66<"));
  assert.ok(html.includes("1 人在用"));
  assert.ok(html.includes("1 个赞"));
  assert.ok(html.includes('href="agentferry://plugin?name=github%3Amiaocell%2Fagentferry-doubao-work-auth"'));
  assert.ok(html.includes('href="https://github.com/miaocell/agentferry-doubao-work-auth"'));
  assert.ok(html.includes('src="/api/icon?url=https%3A%2F%2Favatars.githubusercontent.com%2Fu%2F1%3Fv%3D4"'));
  assert.ok(html.includes("agentferry plugin add github:miaocell/agentferry-doubao-work-auth"));
  assert.ok(html.includes("location.href=link"));
  assert.ok(html.includes("非官方插件"));
  assert.ok(!html.includes('name="robots" content="noindex"'), "listed plugin is indexable");
  assert.ok(html.includes(`nonce="${nonce}"`));
});

test("pluginpage: renders community registry plugin without unofficial warning, maps local icons, and unlisted plugin with noindex + warning", async () => {
  const res = await worker.fetch(new Request("https://useagentferry.ai/p/@agentferry-community/opencode-zed-auth"), {}, ctx);
  assert.equal(res.status, 200);
  const html = await res.text();
  assert.ok(html.includes("<h1>Zed</h1>"));
  assert.ok(html.includes("agentferry community"));
  assert.ok(html.includes('href="agentferry://plugin?name=%40agentferry-community%2Fopencode-zed-auth"'));
  assert.ok(!html.includes('class="warn"'), "community plugin has no unofficial warning");
  assert.ok(!html.includes('name="robots" content="noindex"'));
  assert.ok(html.includes('class="pz"'), "unknown icon slug falls back to plug glyph");

  const monoRes = await worker.fetch(new Request("https://useagentferry.ai/p/@agentferry-community/opencode-zen-free-auth"), {}, ctx);
  assert.equal(monoRes.status, 200);
  const monoHtml = await monoRes.text();
  assert.ok(monoHtml.includes('<img id="icon" class="bird" src="/icons/opencode.svg"'), "mono local icon gets dark-mode inversion class");

  const colorRes = await worker.fetch(new Request("https://useagentferry.ai/p/@agentferry-community/opencode-zcode-auth"), {}, ctx);
  assert.equal(colorRes.status, 200);
  const colorHtml = await colorRes.text();
  assert.ok(colorHtml.includes('<img id="icon" src="/icons/zcode.png"'), "color local icon renders without bird class");

  const unlisted = await worker.fetch(new Request("https://useagentferry.ai/p/opencode-unlisted-demo?lang=ja"), {}, ctx);
  assert.equal(unlisted.status, 200);
  const uhtml = await unlisted.text();
  assert.match(uhtml, /<html lang="ja">/);
  assert.ok(uhtml.includes('name="robots" content="noindex"'), "unlisted plugin sets noindex");
  assert.ok(uhtml.includes("一覧にないプラグインです"));
  assert.ok(uhtml.includes('href="agentferry://plugin?name=opencode-unlisted-demo"'));
  assert.ok(uhtml.includes("agentferry plugin add opencode-unlisted-demo"));

  const head = await worker.fetch(new Request("https://useagentferry.ai/p/opencode-unlisted-demo", { method: "HEAD" }), {}, ctx);
  assert.equal(head.status, 200);
  assert.equal(await head.text(), "");
});

test("pluginpage: escapes untrusted metadata and ignores unsafe icon/source URLs", async () => {
  const res = await page(
    new Request("https://useagentferry.ai/p/opencode-xss-test"),
    {},
    ctx,
    {
      registry: async () => ({ plugins: [] }),
      tagged: async () => ({
        plugins: [
          {
            spec: "opencode-xss-test",
            name: `<script>alert(1)</script>`,
            owner: `"evil"`,
            description: `<img src=x onerror=alert(1)>`,
            icon: "javascript:alert(1)",
            url: "javascript:alert(1)",
          },
        ],
      }),
    },
  );
  assert.equal(res.status, 200);
  const html = await res.text();
  assert.ok(!html.includes("<script>alert(1)</script>"));
  assert.ok(!html.includes("javascript:alert(1)"));
  assert.ok(html.includes("&lt;script&gt;alert(1)&lt;/script&gt;"));
  assert.ok(html.includes('href="https://www.npmjs.com/package/opencode-xss-test"'));
});

test("pluginpage: a data:image icon from package.json shows, served from the page's own ?icon", async () => {
  // agentferry-gemini-web's own agentferry.icon is a data:image/svg+xml URI, as
  // 596 of the 1121 Discover plugins' are; the page drew the plug for them
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="9" fill="#3B82F6"/></svg>`;
  const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";
  const tagged = {
    plugins: [
      { spec: "agentferry-gemini-web", owner: "501NoClue", icon: "data:image/svg+xml;base64," + btoa(svg) },
      { spec: "github:someone/pngicon", repo: "someone/pngicon", icon: "data:image/png;base64," + png },
      { spec: "plain-svg", icon: "data:image/svg+xml," + encodeURIComponent(svg) },
      { spec: "not-a-picture", icon: "data:image/png;base64," + btoa("<html><script>alert(1)</script></html>") },
      { spec: "too-big", icon: "data:image/png;base64," + "A".repeat(3 << 19) },
    ],
  };
  const opts = { registry: async () => ({ plugins: [] }), tagged: async () => tagged };
  const get = (path) => page(new Request("https://useagentferry.ai" + path), {}, ctx, opts);

  const res = await get("/p/agentferry-gemini-web");
  const html = await res.text();
  assert.ok(html.includes('<img id="icon" src="/p/agentferry-gemini-web?icon"'), "the page's tile is the plugin's own icon");
  assert.ok(!html.includes("data:image"), "the page itself stays small");
  assert.match(res.headers.get("Content-Security-Policy"), /img-src 'self';/);

  const pic = await get("/p/agentferry-gemini-web?icon");
  assert.equal(pic.status, 200);
  assert.equal(pic.headers.get("Content-Type"), "image/svg+xml");
  assert.match(pic.headers.get("Content-Security-Policy"), /sandbox/);
  assert.equal(pic.headers.get("X-Content-Type-Options"), "nosniff");
  assert.equal(await pic.text(), svg);

  const gh = await (await get("/p/github/someone/pngicon")).text();
  assert.ok(gh.includes('<img id="icon" src="/p/github/someone/pngicon?icon"'));
  const ghPic = await get("/p/github/someone/pngicon?icon");
  assert.equal(ghPic.headers.get("Content-Type"), "image/png");
  assert.equal(Buffer.from(await ghPic.arrayBuffer()).toString("base64"), png);

  const plain = await get("/p/plain-svg?icon");
  assert.equal(plain.headers.get("Content-Type"), "image/svg+xml");
  assert.equal(await plain.text(), svg);

  // bytes that aren't a picture are never served, whatever the URI says
  assert.equal((await get("/p/not-a-picture?icon")).status, 404);
  // over the app's 1.5 MB data URI bound: the plug, and no ?icon
  assert.ok((await (await get("/p/too-big")).text()).includes('class="pz"'));
  assert.equal((await get("/p/too-big?icon")).status, 404);
  assert.equal((await get("/p/nobody-lists-me?icon")).status, 404);
});
