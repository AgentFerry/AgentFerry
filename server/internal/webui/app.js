/* The server console's one script. It talks to the same /v2 API the clients
   use, keeps the token in sessionStorage, and builds the page with
   createElement: nothing from the server is ever inserted as HTML. */
"use strict";

const $ = (sel, root = document) => root.querySelector(sel);

const state = {
  token: sessionStorage.getItem("af.token") || "",
  me: null,
  self: null,
  devices: [],
  filter: { device: "", agent: "", project: "", q: "" },
  gen: 0,
  signingOut: false,
};

// ---------- small helpers ----------
function el(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text !== undefined && text !== null) n.textContent = String(text);
  return n;
}

function enc(v) { return encodeURIComponent(v == null ? "" : String(v)); }

function parseTime(v) {
  if (!v) return null;
  const d = new Date(v);
  if (Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return null;
  return d;
}

function ago(d) {
  const sec = Math.max(0, Math.round((Date.now() - d.getTime()) / 1000));
  if (sec < 60) return "just now";
  const min = Math.round(sec / 60);
  if (min < 60) return min + (min === 1 ? " minute ago" : " minutes ago");
  const hr = Math.round(min / 60);
  if (hr < 24) return hr + (hr === 1 ? " hour ago" : " hours ago");
  const day = Math.round(hr / 24);
  if (day < 30) return day + (day === 1 ? " day ago" : " days ago");
  return d.toLocaleDateString();
}

function when(v) {
  const d = parseTime(v);
  if (!d) return "—";
  const diff = Date.now() - d.getTime();
  if (diff >= 0 && diff < 7 * 86400000) return ago(d);
  return d.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

function fullTime(v) {
  const d = parseTime(v);
  return d ? d.toLocaleString() : "—";
}

function fmtBytes(n) {
  n = Number(n) || 0;
  if (n < 1024) return n + " B";
  const units = ["KB", "MB", "GB", "TB"];
  let i = -1;
  do { n /= 1024; i++; } while (n >= 1024 && i < units.length - 1);
  return (n < 10 ? n.toFixed(1) : Math.round(n)) + " " + units[i];
}

function plural(n, one, many) { return n === 1 ? one : many; }

function deviceLabel(id) {
  if (!id) return "—";
  const d = state.devices.find((x) => x.id === id);
  return d ? d.name || d.id.slice(0, 8) : id.slice(0, 8);
}

function roleLabel(p) {
  if (p.role === "user") return "You";
  if (p.role === "assistant") return "Agent";
  if (p.role === "tool") return p.name || "Tool";
  return "Context";
}

function toast(msg, kind) {
  const t = $("#toast");
  t.textContent = msg;
  t.className = "toast show" + (kind === "err" ? " err" : "");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { t.className = "toast"; }, 4200);
}

function failInto(root, e) {
  root.replaceChildren();
  const box = el("div", "err", e && e.message ? e.message : String(e));
  root.append(box);
}

// ---------- the API ----------
async function api(path, opts = {}) {
  const headers = Object.assign({ "Content-Type": "application/json" }, opts.headers || {});
  if (state.token) headers.Authorization = "Bearer " + state.token;
  const res = await fetch(path, Object.assign({}, opts, { headers }));
  if (res.status === 401 && state.token) {
    signOut("Your sign-in ended. Sign in again.", false);
    throw new Error("Your sign-in ended. Sign in again.");
  }
  const text = await res.text();
  let data = null;
  if (text) { try { data = JSON.parse(text); } catch { data = null; } }
  if (!res.ok) {
    const err = new Error((data && data.error) || res.statusText || ("HTTP " + res.status));
    err.status = res.status;
    err.code = data && data.code;
    throw err;
  }
  return data;
}

async function loadDevices() {
  const out = await api("/v2/devices");
  state.devices = out.devices || [];
}

// ---------- sign-in and the shell ----------
function defaultDeviceName() {
  const ua = navigator.userAgent;
  const browser = /Edg\//.test(ua) ? "Edge" : /Chrome\//.test(ua) ? "Chrome"
    : /Firefox\//.test(ua) ? "Firefox" : /Safari\//.test(ua) ? "Safari" : "Browser";
  const os = /Windows/.test(ua) ? "Windows" : /Mac OS X/.test(ua) ? "macOS"
    : /Android/.test(ua) ? "Android" : /Linux/.test(ua) ? "Linux" : "Web";
  return "Web · " + browser + " on " + os;
}

function showLogin(msg) {
  closeModal();
  state.me = null;
  state.self = null;
  $("#app").hidden = true;
  $("#login").hidden = false;
  const m = $("#login-msg");
  m.textContent = msg || "";
  m.className = "login-msg";
  $("#login-user").focus();
}

function showApp() {
  $("#login").hidden = true;
  $("#app").hidden = false;
  $("#me-name").textContent = state.me.display_name || state.me.username;
  $("#me-sub").textContent = "@" + state.me.username + (state.self ? " · " + (state.self.name || "this browser") : "");
  $("#nav-admin").hidden = !state.me.admin;
}

async function signOut(message, revoke = true) {
  if (state.signingOut) return;
  state.signingOut = true;
  if (revoke && state.self) {
    try { await api("/v2/devices/" + enc(state.self.id), { method: "DELETE" }); } catch { /* local sign-out still happens */ }
  }
  sessionStorage.removeItem("af.token");
  state.token = "";
  state.signingOut = false;
  location.hash = "";
  showLogin(message || "");
}

async function signIn(ev) {
  ev.preventDefault();
  const btn = $("#login-submit");
  const msg = $("#login-msg");
  btn.disabled = true;
  msg.className = "login-msg";
  msg.textContent = "Signing in…";
  try {
    const out = await api("/v2/accounts/login", {
      method: "POST",
      body: JSON.stringify({
        username: $("#login-user").value.trim(),
        password: $("#login-pass").value,
        device: { name: $("#login-device").value.trim() || defaultDeviceName(), platform: navigator.platform || "web" },
      }),
    });
    state.token = out.token;
    state.me = out.account;
    state.self = out.device;
    sessionStorage.setItem("af.token", state.token);
    $("#login-pass").value = "";
    await loadDevices();
    showApp();
    if (!location.hash) location.hash = "#/overview";
    render();
  } catch (e) {
    msg.className = "login-msg";
    msg.textContent = e.message || String(e);
  } finally {
    btn.disabled = false;
  }
}

async function serverInfo() {
  try {
    const info = await api("/v2/info");
    const v = "v" + (info.version || "dev");
    $("#server-version").textContent = v;
    $("#login-server").textContent = location.host + " · " + v + " · protocol " + (info.protocol || "?");
  } catch { /* the sign-in page still works without it */ }
}

// ---------- routing ----------
const titles = {
  overview: "Overview", projects: "Projects", sessions: "Conversations",
  devices: "Computers", failures: "Not stored", library: "Library",
  knowledge: "Knowledge", admin: "Accounts",
};

function currentRoute() {
  const raw = location.hash.replace(/^#\/?/, "");
  const [name, qs] = raw.split("?");
  return { name: name || "overview", params: new URLSearchParams(qs || "") };
}

function go(name, params) {
  const keep = {};
  if (params) {
    for (const [k, v] of Object.entries(params)) if (v !== "" && v != null) keep[k] = v;
  }
  const qs = new URLSearchParams(keep).toString();
  const hash = "#/" + name + (qs ? "?" + qs : "");
  if (location.hash === hash) render();
  else location.hash = hash;
}

function setActive(name) {
  for (const b of document.querySelectorAll(".nav-item")) {
    const on = b.dataset.view === name;
    b.classList.toggle("active", on);
    if (on) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
}

async function render() {
  if (!state.me) return;
  const { name, params } = currentRoute();
  if (name === "admin" && !state.me.admin) {
    go("overview");
    return;
  }
  if (name === "sessions") {
    state.filter = {
      device: params.get("device") || "",
      agent: params.get("agent") || "",
      project: params.get("project") || "",
      q: params.get("q") || "",
    };
  }
  setActive(name);
  $("#top-title").textContent = titles[name] || "";
  const root = $("#view");
  const gen = ++state.gen;
  root.replaceChildren(el("div", "skeleton", "Reading from the server…"));
  const views = {
    overview: viewOverview, projects: viewProjects, sessions: viewSessions,
    devices: viewDevices, failures: viewFailures, library: viewLibrary,
    knowledge: viewKnowledge, admin: viewAdmin,
  };
  const fn = views[name];
  if (!fn) {
    root.replaceChildren(el("div", "empty", "There is no page named " + name + "."));
    return;
  }
  try {
    await fn(root, gen);
  } catch (e) {
    if (gen === state.gen) failInto(root, e);
  }
}

function page(title, subtitle, actions) {
  const wrap = el("div", "page");
  const head = el("div", "page-head");
  const left = el("div");
  left.append(el("h1", "", title));
  if (subtitle) left.append(el("p", "", subtitle));
  head.append(left);
  if (actions) {
    const right = el("div", "head-actions");
    right.append(actions);
    head.append(right);
  }
  wrap.append(head);
  return wrap;
}

function tableRow(cls, cells, head = false) {
  const row = el("div", "row " + cls + (head ? " head" : ""));
  for (const cell of cells) {
    if (cell instanceof Node) row.append(cell);
    else row.append(el("div", "cell", cell == null ? "" : cell));
  }
  return row;
}

function emptyCard(text) {
  const card = el("div", "card");
  card.append(el("div", "empty", text));
  return card;
}

// clickRow makes a table row behave like a button for the mouse and the
// keyboard alike.
function clickRow(row, fn) {
  row.tabIndex = 0;
  row.setAttribute("role", "button");
  row.onclick = fn;
  row.onkeydown = (ev) => {
    if (ev.key === "Enter" || ev.key === " ") {
      ev.preventDefault();
      fn();
    }
  };
  return row;
}

// ---------- overview ----------
async function viewOverview(root, gen) {
  const [sessionsOut, failuresOut] = await Promise.all([
    api("/v2/sync/sessions?limit=200"),
    api("/v2/sync/failures?limit=20"),
  ]);
  if (gen !== state.gen) return;
  const sessions = sessionsOut.sessions || [];
  const failures = failuresOut.failures || [];

  const online = state.devices.filter((d) => !d.revoked);
  const conversations = online.reduce((n, d) => n + (d.sessions || 0), 0);
  const projects = online.reduce((n, d) => n + (d.projects || 0), 0);
  const bytes = online.reduce((n, d) => n + (d.bytes || 0), 0);
  const lastPush = online.map((d) => parseTime(d.last_push)).filter(Boolean).sort((a, b) => b - a)[0];

  const wrap = page("Overview", "What this server holds for " + (state.me.display_name || state.me.username) + ", across every computer signed in to the account.");
  const tiles = el("div", "tiles");
  const tile = (k, v, n) => { const t = el("div", "tile"); t.append(el("div", "k", k), el("div", "v", v), el("div", "n", n)); return t; };
  tiles.append(
    tile("Computers", online.length, online.length === 1 ? "signed in" : "signed in"),
    tile("Conversations", conversations, "pushed to the server"),
    tile("Projects", projects, "folders they ran in"),
    tile("Stored", fmtBytes(bytes), lastPush ? "latest " + ago(lastPush) : "nothing pushed yet"),
  );
  wrap.append(tiles);

  const recent = el("div", "card");
  const rh = el("div", "card-head");
  rh.append(el("h2", "", "Latest conversations"));
  const all = el("button", "btn ghost small", "See all");
  all.type = "button";
  all.onclick = () => go("sessions");
  rh.append(all);
  recent.append(rh);
  const body = el("div", "card-body tight");
  if (!sessions.length) body.append(el("div", "empty", "No conversation has been pushed to this server yet. The desktop app pushes them."));
  else {
    body.append(tableRow("sess", ["Conversation", "Agent", "Project", "Turns", "Last"], true));
    for (const s of sessions.slice(0, 10)) {
      const name = el("div", "cell");
      name.append(el("div", "", s.title || s.key));
      name.append(el("span", "sub", deviceLabel(s.device)));
      const row = tableRow("sess clickable", [name, s.agent || "—", s.project || "—", String(s.turns || 0), when(s.last || s.pushed)]);
      clickRow(row, () => openSession(s));
      body.append(row);
    }
  }
  recent.append(body);
  wrap.append(recent);

  if (failures.length) {
    const fcard = el("div", "card");
    const fh = el("div", "card-head");
    fh.append(el("h2", "", "Not stored"));
    const more = el("button", "btn ghost small", "Open");
    more.type = "button";
    more.onclick = () => go("failures");
    fh.append(more);
    fcard.append(fh);
    const fb = el("div", "card-body tight");
    fb.append(tableRow("fail", ["Kind", "Item", "Reason", "Computer", "When"], true));
    for (const f of failures.slice(0, 5)) {
      fb.append(tableRow("fail", [f.kind || "—", [f.agent, f.key].filter(Boolean).join(" · "), f.reason || "—", deviceLabel(f.device), when(f.at)]));
    }
    fcard.append(fb);
    wrap.append(fcard);
  }

  const cap = el("div", "card");
  const ch = el("div", "card-head");
  ch.append(el("h2", "", "What this console can do"));
  ch.append(el("span", "note", "the server's side, in a browser"));
  cap.append(ch);
  const cb = el("div", "card-body");
  const list = el("div", "cap-list");
  const capRow = (what, where, ready) => {
    const r = el("div", "cap");
    r.append(el("span", "dot" + (ready ? " on" : "")), el("span", "what", what), el("span", "where", where));
    return r;
  };
  list.append(
    capRow("Read projects, conversations and their merged timeline", "here", true),
    capRow("Manage computers, sharing and account data", "here", true),
    capRow("Search the knowledge base and library", "here", true),
    capRow("Scan this computer's agent folders", "AgentFerry desktop app", false),
    capRow("Push conversations to this server", "AgentFerry desktop app", false),
    capRow("Carry a conversation into another agent", "AgentFerry desktop app", false),
  );
  cb.append(list);
  cap.append(cb);
  wrap.append(cap);
  root.replaceChildren(wrap);
}

// ---------- projects ----------
async function viewProjects(root, gen) {
  const out = await api("/v2/sync/projects");
  if (gen !== state.gen) return;
  const projects = out.projects || [];
  const search = el("input");
  search.type = "search";
  search.placeholder = "Filter by name, path or computer";
  const wrap = page("Projects", "Every folder the account's computers have run agents in. Open one to see its conversations.", search);

  const card = el("div", "card");
  const head = el("div", "card-head");
  head.append(el("h2", "", plural(projects.length, "1 project", projects.length + " projects")));
  card.append(head);
  const body = el("div", "card-body tight");
  if (!projects.length) body.append(el("div", "empty", "No project has been pushed yet."));
  else {
    body.append(tableRow("proj", ["Project", "Computer", "Conversations", "Agents", "Last"], true));
    const rows = [];
    for (const p of projects) {
      const name = el("div", "cell");
      name.append(el("div", "", p.name || p.key));
      name.append(el("span", "sub mono", p.path || p.key));
      const agents = (p.agents || []).join(", ") || "—";
      const row = tableRow("proj clickable", [name, deviceLabel(p.device), String(p.sessions || 0), agents, when(p.last || p.updated)]);
      clickRow(row, () => go("sessions", { device: p.device, project: p.key }));
      rows.push({ node: row, text: [p.name, p.key, p.path, deviceLabel(p.device), agents].join(" ").toLowerCase() });
      body.append(row);
    }
    search.oninput = () => {
      const q = search.value.trim().toLowerCase();
      for (const r of rows) r.node.hidden = !!q && !r.text.includes(q);
    };
  }
  card.append(body);
  wrap.append(card);
  root.replaceChildren(wrap);
}

// ---------- conversations ----------
async function viewSessions(root, gen) {
  const qs = new URLSearchParams();
  if (state.filter.device) qs.set("device", state.filter.device);
  if (state.filter.agent) qs.set("agent", state.filter.agent);
  if (state.filter.project) qs.set("project", state.filter.project);
  qs.set("limit", "500");
  const out = await api("/v2/sync/sessions?" + qs.toString());
  if (gen !== state.gen) return;
  let sessions = out.sessions || [];

  const wrap = el("div", "page");
  const head = el("div", "page-head");
  const left = el("div");
  left.append(el("h1", "", "Conversations"));
  left.append(el("p", "", "Each computer pushes its own copy. Open one to read it, or merge the copies into one timeline."));
  head.append(left);
  wrap.append(head);

  const form = el("form", "filters");
  const dev = el("label", "field");
  dev.append(el("span", "", "Computer"));
  const sel = el("select");
  sel.append(new Option("Every computer", ""));
  for (const d of state.devices) sel.append(new Option(d.name || d.id.slice(0, 8), d.id, false, d.id === state.filter.device));
  dev.append(sel);
  const agent = el("label", "field");
  agent.append(el("span", "", "Agent"));
  const agentIn = el("input");
  agentIn.value = state.filter.agent;
  agentIn.placeholder = "claude, codex, …";
  agent.append(agentIn);
  const project = el("label", "field");
  project.append(el("span", "", "Project"));
  const projIn = el("input");
  projIn.value = state.filter.project;
  projIn.placeholder = "folder key";
  project.append(projIn);
  const find = el("label", "field grow");
  find.append(el("span", "", "Containing text in title, key or path"));
  const findIn = el("input");
  findIn.type = "search";
  findIn.value = state.filter.q;
  find.append(findIn);
  const apply = el("button", "btn primary", "Apply");
  apply.type = "submit";
  const clear = el("button", "btn ghost", "Clear");
  clear.type = "button";
  clear.onclick = () => go("sessions");
  form.append(dev, agent, project, find, apply, clear);
  form.onsubmit = (ev) => {
    ev.preventDefault();
    go("sessions", { device: sel.value, agent: agentIn.value.trim(), project: projIn.value.trim(), q: findIn.value.trim() });
  };
  wrap.append(form);

  if (state.filter.q) {
    const q = state.filter.q.toLowerCase();
    sessions = sessions.filter((s) => [s.title, s.key, s.cwd, s.agent, s.project].join(" ").toLowerCase().includes(q));
  }

  const card = el("div", "card");
  const ch = el("div", "card-head");
  ch.append(el("h2", "", plural(sessions.length, "1 conversation", sessions.length + " conversations")));
  const bits = [];
  if (state.filter.device) bits.push(deviceLabel(state.filter.device));
  if (state.filter.agent) bits.push(state.filter.agent);
  if (state.filter.project) bits.push(state.filter.project);
  if (bits.length) ch.append(el("span", "note", bits.join(" · ")));
  card.append(ch);
  const body = el("div", "card-body tight");
  if (!sessions.length) body.append(el("div", "empty", "No conversation matches. The desktop app pushes a computer's conversations to this server."));
  else {
    body.append(tableRow("sess", ["Conversation", "Agent", "Project", "Turns", "Last"], true));
    for (const s of sessions) {
      const name = el("div", "cell");
      name.append(el("div", "", s.title || s.key));
      name.append(el("span", "sub", deviceLabel(s.device) + (s.redacted ? " · secrets scrubbed" : "")));
      const row = tableRow("sess clickable", [name, s.agent || "—", s.project || "—", String(s.turns || 0), when(s.last || s.pushed)]);
      clickRow(row, () => openSession(s));
      body.append(row);
    }
  }
  card.append(body);
  wrap.append(card);
  root.replaceChildren(wrap);
}

// ---------- one conversation, and its merged timeline ----------
function partsList(parts, showBranch) {
  const box = el("div", "parts");
  if (!parts || !parts.length) {
    box.append(el("div", "empty", "This conversation's text was not kept."));
    return box;
  }
  for (const p of parts) {
    const row = el("div", "part " + (p.role || ""));
    const who = el("div", "part-who");
    who.append(el("span", "", roleLabel(p)));
    if (showBranch && p.device) who.append(el("span", "branch", deviceLabel(p.device)));
    row.append(who);
    const txt = el("div", "part-text" + (p.kind === "tool_use" || p.kind === "tool_result" ? " tool" : ""), p.text || "");
    row.append(txt);
    box.append(row);
  }
  return box;
}

async function openSession(s) {
  let full;
  try {
    full = (await api("/v2/sync/sessions/" + enc(s.agent) + "/" + enc(s.key) + "?device=" + enc(s.device))).session;
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  const parts = (full.payload && full.payload.parts) || [];
  const sheet = el("div", "sheet");
  const head = el("div", "sheet-head");
  const title = el("div");
  title.append(el("div", "sheet-title", full.title || full.key));
  const meta = [full.agent, full.project, deviceLabel(full.device), when(full.last || full.pushed)].filter(Boolean).join(" · ");
  title.append(el("div", "sheet-sub", meta));
  head.append(title);
  const close = el("button", "btn ghost small", "Close");
  close.type = "button";
  close.onclick = closeModal;
  head.append(close);
  sheet.append(head);
  sheet.append(el("div", "note", plural(parts.length, "1 message", parts.length + " messages") + " in this computer's copy. Nothing here changes a copy; the merge is read-only."));
  sheet.append(partsList(parts, false));
  const actions = el("div", "sheet-actions");
  const merge = el("button", "btn", "Merged timeline");
  merge.type = "button";
  merge.onclick = () => openTimeline(full);
  actions.append(merge);
  actions.append(el("span", "grow"));
  const close2 = el("button", "btn ghost", "Close");
  close2.type = "button";
  close2.onclick = closeModal;
  actions.append(close2);
  sheet.append(actions);
  openModal(sheet);
}

async function openTimeline(s) {
  let tl;
  try {
    tl = (await api("/v2/sync/sessions/" + enc(s.agent) + "/" + enc(s.key) + "/timeline")).timeline;
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  const sheet = el("div", "sheet");
  const head = el("div", "sheet-head");
  const title = el("div");
  title.append(el("div", "sheet-title", tl.title || s.title || s.key));
  const bits = [tl.agent, plural((tl.copies || []).length, "1 computer", (tl.copies || []).length + " computers")];
  if (tl.diverged) bits.push(tl.shared + " shared, then each computer's own messages");
  else bits.push("every copy is the same");
  if (!tl.complete) bits.push("some text was not kept");
  title.append(el("div", "sheet-sub", bits.join(" · ")));
  head.append(title);
  const close = el("button", "btn ghost small", "Close");
  close.type = "button";
  close.onclick = closeModal;
  head.append(close);
  sheet.append(head);

  const copies = el("div", "copies");
  for (const c of tl.copies || []) {
    const chip = el("span", "chip");
    chip.append(el("b", "", c.device_name || deviceLabel(c.device)));
    chip.append(el("span", "", plural(c.parts || 0, "1 message", (c.parts || 0) + " messages") + (c.cut ? " · cut" : "")));
    copies.append(chip);
  }
  sheet.append(copies);
  sheet.append(el("div", "note", "The shared start appears once. A computer's own continuation follows, marked with its name. This view is read-only; no copy is overwritten."));
  sheet.append(partsList(tl.parts || [], true));

  const actions = el("div", "sheet-actions");
  const back = el("button", "btn", "Back to this copy");
  back.type = "button";
  back.onclick = () => openSession(s);
  actions.append(back);
  actions.append(el("span", "grow"));
  const close2 = el("button", "btn ghost", "Close");
  close2.type = "button";
  close2.onclick = closeModal;
  actions.append(close2);
  sheet.append(actions);
  openModal(sheet);
}

// ---------- computers ----------
async function viewDevices(root, gen) {
  await loadDevices();
  if (gen !== state.gen) return;
  const wrap = page("Computers", "Each computer signed in to this account, and what it has pushed. A revoked computer must sign in again before it can push.");
  const grid = el("div", "devices");
  for (const d of state.devices) {
    const card = el("div", "device");
    const head = el("div", "device-head");
    const name = el("div");
    name.append(el("div", "device-name", d.name || d.id.slice(0, 8)));
    name.append(el("div", "device-meta", [d.platform, "since " + when(d.created_at)].filter(Boolean).join(" · ")));
    head.append(name);
    const badges = el("div", "head-actions");
    if (d.current) badges.append(el("span", "badge accent", "this browser"));
    if (d.revoked) badges.append(el("span", "badge danger", "revoked"));
    head.append(badges);
    card.append(head);
    const stats = el("div", "stats");
    const stat = (v, k) => { const s = el("div", "stat"); s.append(el("b", "", v), el("span", "", k)); return s; };
    stats.append(stat(String(d.sessions || 0), "conversations"), stat(String(d.projects || 0), "projects"), stat(fmtBytes(d.bytes), "stored"));
    card.append(stats);
    const foot = el("div", "device-foot");
    const seen = el("span", "device-meta", d.last_push ? "pushed " + when(d.last_push) : "nothing pushed");
    foot.append(seen);
    const revoke = el("button", "btn small" + (d.revoked ? " ghost" : " danger"), d.current ? "Sign out" : d.revoked ? "Revoked" : "Revoke");
    revoke.type = "button";
    revoke.disabled = !!d.revoked;
    revoke.onclick = async () => {
      if (!window.confirm(d.current ? "Sign this browser out of the server?" : "Revoke “" + (d.name || d.id) + "”? It will have to sign in again.")) return;
      try {
        await api("/v2/devices/" + enc(d.id), { method: "DELETE" });
        if (d.current) { signOut("Signed out of this browser.", false); return; }
        toast("Revoked " + (d.name || "the computer") + ".");
        render();
      } catch (e) { toast(e.message, "err"); }
    };
    foot.append(revoke);
    card.append(foot);
    grid.append(card);
  }
  if (!state.devices.length) grid.append(emptyCard("No computer is signed in yet."));
  wrap.append(grid);
  root.replaceChildren(wrap);
}

// ---------- not stored ----------
async function viewFailures(root, gen) {
  const out = await api("/v2/sync/failures?limit=200");
  if (gen !== state.gen) return;
  const list = out.failures || [];
  const wrap = page("Not stored", "Items a push carried that the server would not take. They are still on the computer that sent them; nothing was silently dropped.");
  const card = el("div", "card");
  const head = el("div", "card-head");
  head.append(el("h2", "", plural(list.length, "1 item", list.length + " items")));
  head.append(el("span", "note", "kept 90 days · the payload is not stored here"));
  card.append(head);
  const body = el("div", "card-body tight");
  if (!list.length) body.append(el("div", "empty", "Nothing was refused."));
  else {
    body.append(tableRow("fail", ["Kind", "Item", "Reason", "Computer", "When"], true));
    for (const f of list) {
      const item = el("div", "cell");
      item.append(el("div", "", [f.agent, f.key].filter(Boolean).join(" · ") || "—"));
      if (f.detail) item.append(el("span", "sub", f.detail));
      body.append(tableRow("fail", [f.kind || "—", item, f.reason || "—", deviceLabel(f.device), when(f.at)]));
    }
  }
  card.append(body);
  wrap.append(card);
  root.replaceChildren(wrap);
}

// ---------- library ----------
async function viewLibrary(root, gen) {
  const kindSel = el("select");
  const kinds = ["", "skill", "mcp", "prompt", "knowledge", "instruction", "subagent", "memory"];
  for (const k of kinds) kindSel.append(new Option(k ? k : "Every kind", k));
  // A kind choice is kept on the state object rather than the hash: it is a
  // filter of this visit, not a link to share.
  kindSel.value = state.libraryKind || "";
  kindSel.onchange = () => { state.libraryKind = kindSel.value; render(); };
  const out = await api("/v2/library/items" + (state.libraryKind ? "?kind=" + enc(state.libraryKind) : ""));
  if (gen !== state.gen) return;
  const items = out.items || [];
  const wrap = page("Library", "Skills, MCP servers, prompts and documents this account keeps on the server.", kindSel);
  const card = el("div", "card");
  const head = el("div", "card-head");
  head.append(el("h2", "", plural(items.length, "1 item", items.length + " items")));
  card.append(head);
  const body = el("div", "card-body tight");
  if (!items.length) body.append(el("div", "empty", "Nothing in the library yet."));
  else {
    body.append(tableRow("proj", ["Name", "Kind", "Source", "Version", "Updated"], true));
    for (const it of items) {
      const name = el("div", "cell");
      name.append(el("div", "", it.name || it.id));
      if (it.description) name.append(el("span", "sub", it.description));
      const row = tableRow("proj clickable", [name, it.kind || "—", it.source || "—", it.version || "—", when(it.updated)]);
      clickRow(row, () => openLibraryItem(it));
      body.append(row);
    }
  }
  card.append(body);
  wrap.append(card);
  root.replaceChildren(wrap);
}

async function openLibraryItem(item) {
  let full;
  try {
    full = (await api("/v2/library/items/" + enc(item.id))).item;
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  const sheet = el("div", "sheet");
  const head = el("div", "sheet-head");
  const title = el("div");
  title.append(el("div", "sheet-title", full.name || full.id));
  title.append(el("div", "sheet-sub", [full.kind, full.version, full.source].filter(Boolean).join(" · ")));
  head.append(title);
  const close = el("button", "btn ghost small", "Close");
  close.type = "button";
  close.onclick = closeModal;
  head.append(close);
  sheet.append(head);
  if (full.description) sheet.append(el("p", "sheet-sub", full.description));
  const pre = el("pre", "json", JSON.stringify(full.payload || {}, null, 2));
  sheet.append(pre);
  const actions = el("div", "sheet-actions");
  const del = el("button", "btn danger", "Delete");
  del.type = "button";
  del.onclick = async () => {
    if (!window.confirm("Delete “" + (full.name || full.id) + "” from the server's library?")) return;
    try {
      await api("/v2/library/items/" + enc(full.id), { method: "DELETE" });
      closeModal();
      toast("Deleted.");
      render();
    } catch (e) { toast(e.message, "err"); }
  };
  actions.append(del, el("span", "grow"));
  const close2 = el("button", "btn ghost", "Close");
  close2.type = "button";
  close2.onclick = closeModal;
  actions.append(close2);
  sheet.append(actions);
  openModal(sheet);
}

// ---------- knowledge ----------
async function viewKnowledge(root, gen) {
  const form = el("form", "filters");
  const field = el("label", "field grow");
  field.append(el("span", "", "Search the knowledge base"));
  const input = el("input");
  input.type = "search";
  input.placeholder = "words from a conversation or document";
  input.value = state.knowledgeQ || "";
  field.append(input);
  const submit = el("button", "btn primary", "Search");
  submit.type = "submit";
  form.append(field, submit);
  const wrap = el("div", "page");
  const head = el("div", "page-head");
  const left = el("div");
  left.append(el("h1", "", "Knowledge"));
  left.append(el("p", "", "Chunks the account's conversations and documents were split into. Vector search is used when the server has an embedding provider; otherwise it searches by words."));
  head.append(left);
  wrap.append(head, form);

  const results = el("div", "card");
  const rh = el("div", "card-head");
  rh.append(el("h2", "", "Results"));
  results.append(rh);
  const body = el("div", "card-body tight");
  results.append(body);
  wrap.append(results);

  const run = async (q) => {
    if (!q) { body.replaceChildren(el("div", "empty", "Type some words to search.")); return; }
    body.replaceChildren(el("div", "skeleton", "Searching…"));
    try {
      const out = await api("/v2/knowledge/search?q=" + enc(q) + "&limit=30");
      const hits = out.results || [];
      body.replaceChildren();
      rh.replaceChildren(el("h2", "", plural(hits.length, "1 result", hits.length + " results")), el("span", "note", out.vector ? "vector + words" : "words"));
      if (!hits.length) { body.append(el("div", "empty", "Nothing matched.")); return; }
      for (const h of hits) {
        const hit = el("div", "hit");
        const top = el("div", "hit-top");
        top.append(el("strong", "", h.name || h.source_key || h.id));
        if (h.kind) top.append(el("span", "badge", h.kind));
        if (h.source_agent) top.append(el("span", "badge", h.source_agent));
        top.append(el("span", "badge accent", (Math.round((h.score || 0) * 100) / 100).toString()));
        hit.append(top);
        hit.append(el("div", "hit-text", h.text || ""));
        body.append(hit);
      }
    } catch (e) {
      body.replaceChildren(el("div", "err", e.message));
    }
  };
  form.onsubmit = (ev) => {
    ev.preventDefault();
    state.knowledgeQ = input.value.trim();
    run(state.knowledgeQ);
  };
  if (state.knowledgeQ) run(state.knowledgeQ);
  else body.append(el("div", "empty", "Type some words to search."));
  root.replaceChildren(wrap);
}

// ---------- administrator: accounts ----------
async function viewAdmin(root, gen) {
  const out = await api("/v2/admin/accounts");
  if (gen !== state.gen) return;
  const accounts = out.accounts || [];
  const create = el("button", "btn primary", "New account");
  create.type = "button";
  create.onclick = () => openCreateAccount();
  const wrap = page("Accounts", "Every account on this server. Administrators can read another account's data, so those reads are written to its audit trail.", create);
  const card = el("div", "card");
  const head = el("div", "card-head");
  head.append(el("h2", "", plural(accounts.length, "1 account", accounts.length + " accounts")));
  card.append(head);
  const body = el("div", "card-body tight");
  body.append(tableRow("acct", ["Account", "Role", "State", "Created", "Actions"], true));
  for (const a of accounts) {
    const name = el("div", "cell");
    name.append(el("div", "", a.username + (a.id === state.me.id ? " (you)" : "")));
    if (a.display_name) name.append(el("span", "sub", a.display_name));
    const role = el("div", "cell");
    role.append(el("span", "badge" + (a.admin ? " accent" : ""), a.admin ? "admin" : "member"));
    const stateCell = el("div", "cell");
    stateCell.append(el("span", "badge" + (a.disabled ? " danger" : ""), a.disabled ? "disabled" : "active"));
    const actions = el("div", "head-actions");
    const small = (label, fn, cls) => { const b = el("button", "btn small" + (cls ? " " + cls : ""), label); b.type = "button"; b.onclick = fn; return b; };
    actions.append(
      small("Audit", () => openAudit(a)),
      small("Data", () => openAccountData(a)),
      small("Password", () => openSetPassword(a)),
    );
    if (a.id !== state.me.id) {
      actions.append(small(a.admin ? "Demote" : "Promote", () => setAdmin(a, !a.admin)));
      actions.append(small(a.disabled ? "Enable" : "Disable", () => setDisabled(a, !a.disabled), a.disabled ? "" : "danger"));
    }
    body.append(tableRow("acct", [name, role, stateCell, when(a.created_at), actions]));
  }
  card.append(body);
  wrap.append(card);
  root.replaceChildren(wrap);
}

function openCreateAccount() {
  const sheet = el("div", "sheet narrow");
  sheet.append(el("div", "sheet-title", "New account"));
  const user = el("label", "field");
  user.append(el("span", "", "Username"));
  const userIn = el("input");
  userIn.autocomplete = "off";
  user.append(userIn);
  const pass = el("label", "field");
  pass.append(el("span", "", "Password (at least 8 characters)"));
  const passIn = el("input");
  passIn.type = "password";
  passIn.autocomplete = "new-password";
  pass.append(passIn);
  const display = el("label", "field");
  display.append(el("span", "", "Display name"));
  const displayIn = el("input");
  display.append(displayIn);
  const admin = el("label", "check");
  const adminIn = el("input");
  adminIn.type = "checkbox";
  admin.append(adminIn, el("span", "", "Administrator"));
  sheet.append(user, pass, display, admin);
  const actions = el("div", "sheet-actions");
  const cancel = el("button", "btn ghost", "Cancel");
  cancel.type = "button";
  cancel.onclick = closeModal;
  const make = el("button", "btn primary", "Create");
  make.type = "button";
  make.onclick = async () => {
    make.disabled = true;
    try {
      await api("/v2/admin/accounts", {
        method: "POST",
        body: JSON.stringify({ username: userIn.value.trim(), password: passIn.value, display_name: displayIn.value.trim(), admin: adminIn.checked }),
      });
      closeModal();
      toast("Account made.");
      render();
    } catch (e) { toast(e.message, "err"); make.disabled = false; }
  };
  actions.append(el("span", "grow"), cancel, make);
  sheet.append(actions);
  openModal(sheet);
  userIn.focus();
}

function openSetPassword(a) {
  const sheet = el("div", "sheet narrow");
  sheet.append(el("div", "sheet-title", "Set a new password"));
  sheet.append(el("p", "sheet-sub", "For " + a.username + ". Their signed-in computers keep working."));
  const field = el("label", "field");
  field.append(el("span", "", "New password (at least 8 characters)"));
  const input = el("input");
  input.type = "password";
  input.autocomplete = "new-password";
  field.append(input);
  sheet.append(field);
  const actions = el("div", "sheet-actions");
  const cancel = el("button", "btn ghost", "Cancel");
  cancel.type = "button";
  cancel.onclick = closeModal;
  const set = el("button", "btn primary", "Set password");
  set.type = "button";
  set.onclick = async () => {
    set.disabled = true;
    try {
      await api("/v2/admin/accounts/" + enc(a.id) + "/password", { method: "POST", body: JSON.stringify({ password: input.value }) });
      closeModal();
      toast("Password changed.");
    } catch (e) { toast(e.message, "err"); set.disabled = false; }
  };
  actions.append(el("span", "grow"), cancel, set);
  sheet.append(actions);
  openModal(sheet);
  input.focus();
}

async function setAdmin(a, on) {
  if (!window.confirm((on ? "Make " : "Stop making ") + a.username + (on ? " an administrator?" : " an administrator?"))) return;
  try {
    await api("/v2/admin/accounts/" + enc(a.id) + "/admin", { method: "POST", body: JSON.stringify({ admin: on }) });
    toast(on ? a.username + " is an administrator." : a.username + " is a member.");
    render();
  } catch (e) { toast(e.message, "err"); }
}

async function setDisabled(a, on) {
  if (!window.confirm((on ? "Disable " : "Enable ") + a.username + "?" + (on ? " They will not be able to sign in." : ""))) return;
  try {
    await api("/v2/admin/accounts/" + enc(a.id) + "/disabled", { method: "POST", body: JSON.stringify({ disabled: on }) });
    toast(on ? "Account disabled." : "Account enabled.");
    render();
  } catch (e) { toast(e.message, "err"); }
}

async function openAudit(a) {
  let out;
  try {
    out = await api("/v2/admin/accounts/" + enc(a.id) + "/audit?limit=200");
  } catch (e) { toast(e.message, "err"); return; }
  const events = out.events || [];
  const sheet = el("div", "sheet");
  const head = el("div", "sheet-head");
  const title = el("div");
  title.append(el("div", "sheet-title", "Audit of " + a.username));
  title.append(el("div", "sheet-sub", plural(events.length, "1 event", events.length + " events") + " · newest first"));
  head.append(title);
  const close = el("button", "btn ghost small", "Close");
  close.type = "button";
  close.onclick = closeModal;
  head.append(close);
  sheet.append(head);
  const card = el("div", "card");
  const body = el("div", "card-body tight");
  if (!events.length) body.append(el("div", "empty", "Nothing written down for this account."));
  else {
    body.append(tableRow("fail", ["When", "Actor", "Action", "Target", "Detail"], true));
    for (const ev of events) {
      body.append(tableRow("fail", [when(ev.created_at), ev.actor || "—", ev.action || "—", ev.target || "—", ev.detail || "—"]));
    }
  }
  card.append(body);
  sheet.append(card);
  openModal(sheet);
}

async function openAccountData(a) {
  const sheet = el("div", "sheet");
  const head = el("div", "sheet-head");
  const title = el("div");
  title.append(el("div", "sheet-title", a.username + "'s data"));
  title.append(el("div", "sheet-sub", "Read as an administrator; this read is written to the account's audit trail."));
  head.append(title);
  const close = el("button", "btn ghost small", "Close");
  close.type = "button";
  close.onclick = closeModal;
  head.append(close);
  sheet.append(head);
  const body = el("div");
  body.append(el("div", "skeleton", "Reading…"));
  sheet.append(body);
  openModal(sheet);
  try {
    const [pout, sout] = await Promise.all([
      api("/v2/admin/accounts/" + enc(a.id) + "/projects"),
      api("/v2/admin/accounts/" + enc(a.id) + "/sessions?limit=100"),
    ]);
    const projects = pout.projects || [];
    const sessions = sout.sessions || [];
    body.replaceChildren();
    body.append(el("div", "sheet-sub", plural(projects.length, "1 project", projects.length + " projects") + " · " + plural(sessions.length, "1 conversation", sessions.length + " conversations")));
    const list = el("div", "card");
    const lb = el("div", "card-body tight");
    if (!projects.length) lb.append(el("div", "empty", "No project."));
    else {
      lb.append(tableRow("proj", ["Project", "Computer", "Conversations", "Agents", "Last"], true));
      for (const p of projects) {
        const name = el("div", "cell");
        name.append(el("div", "", p.name || p.key));
        name.append(el("span", "sub mono", p.path || p.key));
        lb.append(tableRow("proj", [name, deviceLabel(p.device), String(p.sessions || 0), (p.agents || []).join(", ") || "—", when(p.last || p.updated)]));
      }
    }
    list.append(lb);
    body.append(list);
    const list2 = el("div", "card");
    const l2 = el("div", "card-body tight");
    if (!sessions.length) l2.append(el("div", "empty", "No conversation."));
    else {
      l2.append(tableRow("sess", ["Conversation", "Agent", "Computer", "Turns", "Last"], true));
      for (const s of sessions) {
        l2.append(tableRow("sess", [s.title || s.key, s.agent || "—", deviceLabel(s.device), String(s.turns || 0), when(s.last || s.pushed)]));
      }
    }
    list2.append(l2);
    body.append(list2);
  } catch (e) {
    body.replaceChildren(el("div", "err", e.message));
  }
}

// ---------- modal ----------
function openModal(content) {
  const modal = $("#modal");
  const body = $("#modal-body");
  body.replaceChildren(content);
  modal.hidden = false;
  document.body.classList.add("modal-open");
  body.focus({ preventScroll: true });
}

function closeModal() {
  $("#modal").hidden = true;
  $("#modal-body").replaceChildren();
  document.body.classList.remove("modal-open");
}

// ---------- boot ----------
function bindChrome() {
  $("#login-form").addEventListener("submit", signIn);
  $("#sign-out").addEventListener("click", () => signOut("Signed out.", true));
  $("#refresh").addEventListener("click", async () => {
    try { await loadDevices(); } catch { /* render shows the error */ }
    render();
  });
  for (const b of document.querySelectorAll(".nav-item")) {
    b.addEventListener("click", () => go(b.dataset.view));
  }
  $("#modal").addEventListener("click", (ev) => { if (ev.target === $("#modal")) closeModal(); });
  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !$("#modal").hidden) closeModal();
  });
  window.addEventListener("hashchange", render);
}

async function init() {
  bindChrome();
  $("#login-device").value = defaultDeviceName();
  serverInfo();
  if (!state.token) { showLogin(""); return; }
  try {
    const out = await api("/v2/me");
    state.me = out.account;
    state.self = out.device;
    await loadDevices();
    showApp();
    render();
  } catch (e) {
    showLogin(e.message);
  }
}

init();
