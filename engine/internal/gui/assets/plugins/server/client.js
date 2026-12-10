// Server: this computer connected to an agentferry server the user runs
// (server/, internal/serverlink). The server's account is not any agent's:
// every computer signed in to it sees the same projects and conversations
// there, and the user hands items from one to another here. Everything
// comes from /api/server-link.
//
// A page of the built-in `server` plugin (kernel.js), its words in i18n.js
// beside this file. Classic script, loaded before app.js.
agentferry.plugin("server", (ctx) => {
  let page = null;
  let data = null; // /api/server-link: the link, the account and its devices
  let failed = ""; // the state couldn't be read at all
  let tab = "projects"; // projects | inbox | library
  let projects = null, inbox = null, library = null;
  let tabErr = ""; // the listed tab's last failure
  let device = ""; // the computer whose projects are shown ("" for all)
  let open = new Set(); // the projects unfolded, by "device\nkey"
  let sessionsOf = new Map(); // "device\nproject" → the project's sessions
  let busy = false;
  let formErr = "";
  // what the setup card holds while it is drawn again
  const form = { url: "", username: "", password: "", device: "", register: false };

  const hostOf = (u) => {
    try { return new URL(u).host; } catch { return u || ""; }
  };
  const deviceName = (id) => (data?.devices || []).find((d) => d.id === id)?.name || id;
  const current = () => (data?.devices || []).find((d) => d.current) || data?.device || null;
  const others = () => (data?.devices || []).filter((d) => !d.current && !d.revoked);
  const projKey = (p) => p.device + "\n" + p.key;

  // ---------- reading ----------
  async function load() {
    failed = "";
    try {
      data = await api("server-link");
    } catch (e) {
      failed = e?.message || String(e);
      data = null;
      draw();
      return;
    }
    if (data && !data.connected) { projects = inbox = library = null; draw(); return; }
    await refresh();
  }

  // refresh reads the three lists together: whichever answers is shown,
  // and a server that went away is the state's Offline, not a red page.
  async function refresh() {
    tabErr = "";
    const [p, i, l] = await Promise.allSettled([
      api("server-link/projects"),
      api("server-link/inbox"),
      api("server-link/library"),
    ]);
    projects = p.status === "fulfilled" ? p.value.projects || [] : null;
    inbox = i.status === "fulfilled" ? i.value.deliveries || [] : null;
    library = l.status === "fulfilled" ? l.value.items || [] : null;
    if (["projects", "inbox", "library"].includes(tab)) {
      const e = { projects: p, inbox: i, library: l }[tab];
      tabErr = e.status === "rejected" ? e.reason?.message || String(e.reason) : "";
    }
    draw();
  }

  async function connect(register) {
    if (busy) return;
    busy = true;
    formErr = "";
    draw();
    try {
      data = await api("server-link/connect", {
        url: form.url, username: form.username, password: form.password,
        device: form.device, register,
      });
      form.password = "";
      form.register = false;
      busy = false;
      await refresh();
      status(t("Connected to {server}", { server: hostOf(data.url) }), "ok");
    } catch (e) {
      formErr = e?.message || String(e);
      busy = false;
      draw();
    }
  }

  async function push(all) {
    if (busy) return;
    busy = true;
    status(t("Pushing this computer's conversations…"));
    draw();
    try {
      const out = await api("server-link/push", { all: !!all });
      const parts = [
        out.sessions ? t(out.sessions === 1 ? "Sent {n} conversation" : "Sent {n} conversations", { n: out.sessions }) : t("Nothing new to send"),
        out.unchanged ? t(out.unchanged === 1 ? "{n} already there" : "{n} already there", { n: out.unchanged }) : "",
        out.skipped ? t("{n} skipped", { n: out.skipped }) : "",
      ].filter(Boolean);
      status(parts.join(" · "), "ok");
      await refresh();
    } catch (e) {
      status(t("The push didn't finish: {error}", { error: e?.message || String(e) }), "err");
      busy = false;
      draw();
      return;
    }
    busy = false;
    draw();
  }

  async function disconnect() {
    if (busy) return;
    busy = true;
    try {
      data = await api("server-link/disconnect");
      projects = inbox = library = null;
      open.clear();
      sessionsOf.clear();
      status(t("Disconnected from the server"), "ok");
    } catch (e) {
      status(t("Couldn't disconnect: {error}", { error: e?.message || String(e) }), "err");
    }
    busy = false;
    draw();
  }

  async function unfold(p) {
    const k = projKey(p);
    if (open.has(k)) { open.delete(k); draw(); return; }
    open.add(k);
    draw();
    if (sessionsOf.has(k)) return;
    try {
      const out = await api("server-link/sessions?device=" + encodeURIComponent(p.device) + "&project=" + encodeURIComponent(p.key) + "&limit=500");
      sessionsOf.set(k, out.sessions || []);
      draw();
    } catch (e) {
      sessionsOf.set(k, null);
      status(t("Couldn't read this project's conversations: {error}", { error: e?.message || String(e) }), "err");
      draw();
    }
  }

  async function saveSession(deviceID, agent, key) {
    try {
      const out = await api("server-link/save", { device: deviceID, agent, key });
      status(t("Saved to {path}", { path: out.path }), "ok");
    } catch (e) {
      status(t("Couldn't save it: {error}", { error: e?.message || String(e) }), "err");
    }
  }

  async function saveDelivery(d) {
    try {
      const list = d.sessions || [];
      if (!list.length) return;
      let saved = 0;
      for (const s of list) {
        await api("server-link/save", { device: d.item_device || d.from_device || "", agent: s.agent, key: s.key });
        saved++;
      }
      status(t(saved === 1 ? "Saved {n} conversation" : "Saved {n} conversations", { n: saved }), "ok");
    } catch (e) {
      status(t("Couldn't save it: {error}", { error: e?.message || String(e) }), "err");
    }
  }

  async function ack(d) {
    try {
      await api("server-link/ack", { id: d.id });
      inbox = (inbox || []).filter((x) => x.id !== d.id);
      draw();
      status(t("Marked as done"), "ok");
    } catch (e) {
      status(t("Couldn't mark it done: {error}", { error: e?.message || String(e) }), "err");
    }
  }

  async function saveLibrary(item) {
    try {
      const out = await api("server-link/library/save", { id: item.id });
      status(t("Saved to {path}", { path: out.path }), "ok");
    } catch (e) {
      status(t("Couldn't save it: {error}", { error: e?.message || String(e) }), "err");
    }
  }

  async function reveal() {
    try { await api("server-link/reveal", {}); } catch (e) { status(t("Couldn't open the folder: {error}", { error: e?.message || String(e) }), "err"); }
  }

  // ---------- the transcript ----------
  async function showSession(s, deviceID) {
    let whole = s;
    if (!whole.payload) {
      try {
        whole = await api("server-link/session?device=" + encodeURIComponent(deviceID) + "&agent=" + encodeURIComponent(s.agent) + "&key=" + encodeURIComponent(s.key));
      } catch (e) {
        status(t("Couldn't read the conversation: {error}", { error: e?.message || String(e) }), "err");
        return;
      }
    }
    const parts = whole.payload?.parts || [];
    const ed = el("div", "list sv-sheet sv-read");
    const head = el("div", "sv-read-head");
    const who = el("div", "who");
    who.append(
      el("div", "name", s.title || s.key),
      el("div", "sub", [t(parts.length === 1 ? "{n} message" : "{n} messages", { n: parts.length }), s.cwd, deviceName(deviceID)].filter(Boolean).join(" · ")),
    );
    head.append(who);
    ed.append(head);
    const body = el("div", "sv-read-body");
    if (!parts.length) body.append(el("div", "empty-state", t("This conversation's text wasn't kept.")));
    for (const p of parts) {
      const row = el("div", "sv-part " + (p.role || ""));
      const label = p.role === "user" ? t("You") : p.role === "assistant" ? t("Agent") : p.role === "tool" ? (p.name || t("Tool")) : t("Context");
      row.append(el("div", "sv-part-who", label));
      const txt = el("div", "sv-part-text", p.text || "");
      if (p.kind === "tool_use" || p.kind === "tool_result") txt.classList.add("sv-tool");
      row.append(txt);
      body.append(row);
    }
    ed.append(body);
    const bar = el("div", "bar");
    const save = el("button", "text", t("Save"));
    save.type = "button";
    save.onclick = () => saveSession(deviceID, s.agent, s.key);
    const share = el("button", "text", t("Share"));
    share.type = "button";
    share.onclick = () => askShare("session", [{ device: deviceID, key: s.agent + ":" + s.key }], s.title || s.key, deviceID);
    const close = el("button", "text", t("Close"));
    close.type = "button";
    close.onclick = () => closeModal();
    bar.append(el("span", "grow"), save, share, close);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    close.focus({ preventScroll: true });
  }

  // ---------- sharing ----------
  // askShare hands the user's chosen items to the computers they tick, and
  // only to those: no other computer sees anything the user didn't send.
  function askShare(kind, items, title, sourceDevice) {
    const devices = (data?.devices || []).filter((d) => !d.revoked);
    const chosen = new Set(devices.filter((d) => d.id !== sourceDevice && !d.current).map((d) => d.id));
    const ed = el("div", "list sv-sheet");
    ed.append(el("b", "sv-sheet-title", t("Share {name}", { name: title })));
    ed.append(el("p", "sv-sheet-sub", t("Choose the computers to send it to. Only the ones you tick can see it.")));
    if (!devices.length) {
      ed.append(el("div", "empty-state", t("Sign in another computer to send it there.")));
    }
    const boxes = [];
    for (const d of devices) {
      const lab = el("label", "sv-dev-pick");
      const c = el("input", "sm-check");
      c.type = "checkbox";
      c.checked = chosen.has(d.id);
      c.onchange = () => { c.checked ? chosen.add(d.id) : chosen.delete(d.id); };
      boxes.push([c, d.id]);
      lab.append(c, el("span", "name", d.name || d.id), el("span", "note", d.current ? t("This computer") : d.platform || ""));
      ed.append(lab);
    }
    const note = el("input", "set-field sv-note");
    note.type = "text";
    note.placeholder = t("A note for them (optional)");
    note.setAttribute("aria-label", t("A note for them (optional)"));
    ed.append(note);
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "text", t("Send"));
    go.type = "button";
    go.disabled = !chosen.size;
    go.onclick = async (e) => {
      e.stopPropagation();
      go.disabled = true;
      go.classList.add("busy");
      try {
        const out = await api("server-link/share", { kind, items, targets: [...chosen], note: note.value.trim() });
        closeModal();
        status(t(out.deliveries === 1 ? "Sent to {n} computer" : "Sent to {n} computers", { n: out.deliveries }), "ok");
        if (inbox) refresh();
      } catch (err) {
        go.disabled = false;
        go.classList.remove("busy");
        status(t("Couldn't send it: {error}", { error: err?.message || String(err) }), "err");
      }
    };
    // a device is not itself: ticking it would only hand it back
    for (const [c, id] of boxes) c.onchange = () => { c.checked ? chosen.add(id) : chosen.delete(id); go.disabled = !chosen.size; };
    bar.append(el("span", "grow"), cancel, go);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    cancel.focus({ preventScroll: true });
  }

  function askRevoke(d) {
    const ed = el("div", "list sv-sheet");
    ed.append(el("b", "sv-sheet-title", t("Sign out {name}?", { name: d.name || d.id })));
    ed.append(el("p", "sv-sheet-sub", t("That computer's link stops working at once. Its conversations stay here, and signing in again makes a new link.")));
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "text danger", t("Sign out"));
    go.type = "button";
    go.onclick = async (e) => {
      e.stopPropagation();
      go.disabled = true;
      go.classList.add("busy");
      try {
        await api("server-link/revoke", { id: d.id });
        closeModal();
        status(t("Signed out {name}", { name: d.name || d.id }), "ok");
        await refresh();
      } catch (err) {
        go.disabled = false;
        go.classList.remove("busy");
        status(t("Couldn't sign it out: {error}", { error: err?.message || String(err) }), "err");
      }
    };
    bar.append(el("span", "grow"), cancel, go);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    cancel.focus({ preventScroll: true });
  }

  // ---------- drawing ----------
  function setupCard() {
    const card = el("div", "list sv-setup");
    const inner = el("div", "sv-setup-in");
    inner.append(el("h2", "sv-setup-title", t("Connect this computer to your server")));
    inner.append(el("p", "sv-setup-sub", t("The server keeps one account for all your computers. Signed in, each sees the same projects and conversations, and you choose what to hand to which computer. It is the server's account, not any agent's sign-in.")));
    const field = (label, input) => {
      const l = el("label", "sv-field");
      l.append(el("span", "sv-label", label), input);
      return l;
    };
    const url = el("input", "set-field");
    url.type = "text";
    url.placeholder = "https://agentferry.example.com";
    url.value = form.url;
    url.oninput = () => { form.url = url.value.trim(); };
    const user = el("input", "set-field");
    user.type = "text";
    user.autocomplete = "username";
    user.value = form.username;
    user.oninput = () => { form.username = user.value.trim(); };
    const pass = el("input", "set-field");
    pass.type = "password";
    pass.autocomplete = "current-password";
    pass.value = form.password;
    pass.oninput = () => { form.password = pass.value; };
    const name = el("input", "set-field");
    name.type = "text";
    name.value = form.device || data?.hostname || "";
    name.oninput = () => { form.device = name.value.trim(); };
    inner.append(
      field(t("Server address"), url),
      field(t("Account"), user),
      field(t("Password"), pass),
      field(t("This computer's name"), name),
    );
    if (formErr) inner.append(el("div", "sv-err", formErr));
    const bar = el("div", "sv-setup-bar");
    const go = el("button", "text primary sv-primary", form.register ? t("Create the account and connect") : t("Connect"));
    go.type = "button";
    go.disabled = busy || !form.url || !form.username || !form.password;
    go.onclick = () => connect(form.register);
    const reg = el("button", "text", form.register ? t("Sign in to an account instead") : t("Create a new account on this server"));
    reg.type = "button";
    reg.onclick = () => { form.register = !form.register; formErr = ""; draw(); };
    bar.append(go, reg);
    inner.append(bar);
    inner.append(el("p", "sv-setup-foot", t("The address is where the server was put, such as http://127.0.0.1:17640 on your own computer or https://agentferry.example.com online.")));
    card.append(inner);
    return card;
  }

  function head() {
    const h = el("div", "usage-head sm-head sv-head");
    const who = el("div", "sv-head-who");
    who.append(el("span", "sv-title", t("Server")), el("span", "sv-addr", hostOf(data.url)));
    const account = el("span", "sv-account", data.account ? "@" + data.account.username : data.username || "");
    h.append(who, account);
    const folder = el("button", "text", t("Open folder"));
    folder.type = "button";
    folder.title = t("Where conversations taken from the server are saved");
    folder.onclick = (e) => { e.stopPropagation(); reveal(); };
    const pushBtn = el("button", "text sv-push", busy ? t("Pushing…") : t("Push this computer"));
    pushBtn.type = "button";
    pushBtn.disabled = busy;
    pushBtn.title = t("Send this computer's conversations to the server, redacted");
    pushBtn.onclick = (e) => {
      e.stopPropagation();
      openProtoMenu(pushBtn, [
        { v: "new", name: t("Push what changed"), note: t("Only conversations that changed since the last push") },
        { v: "all", name: t("Push everything"), note: t("Every conversation again") },
      ], "new", (v) => push(v === "all"), t("Push"), "sv-menu", "right");
    };
    const off = el("button", "text", t("Disconnect"));
    off.type = "button";
    off.disabled = busy;
    off.onclick = (e) => { e.stopPropagation(); disconnect(); };
    h.append(el("span", "grow"), folder, pushBtn, off);
    return h;
  }

  function offlineBar() {
    if (!data?.offline) return null;
    const bar = el("div", "sv-offline");
    bar.setAttribute("role", "status");
    bar.append(el("b", "", t("The server isn't answering.")), el("span", "", data.offline));
    return bar;
  }

  function deviceBar() {
    const box = el("div", "sv-devices");
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", t("Computers"));
    const all = el("button", "sv-dev" + (device ? "" : " on"));
    all.type = "button";
    all.setAttribute("aria-pressed", String(!device));
    all.append(el("span", "name", t("All computers")));
    all.onclick = () => { device = ""; draw(); };
    box.append(all);
    for (const d of data.devices || []) {
      const wrap = el("span", "sv-dev-wrap" + (device === d.id ? " on" : ""));
      const pick = el("button", "sv-dev");
      pick.type = "button";
      pick.disabled = d.revoked;
      pick.setAttribute("aria-pressed", String(device === d.id));
      pick.append(el("span", "name", d.name || d.id));
      const bits = [d.current ? t("This computer") : d.platform || "", d.last_seen_at ? ago(d.last_seen_at) : ""].filter(Boolean);
      if (bits.length) pick.append(el("span", "note", bits.join(" · ")));
      pick.onclick = () => { device = device === d.id ? "" : d.id; draw(); };
      wrap.append(pick);
      if (!d.current) {
        const x = el("button", "sv-dev-x");
        x.type = "button";
        x.title = t("Sign out {name}", { name: d.name || d.id });
        x.setAttribute("aria-label", x.title);
        x.textContent = "×";
        x.onclick = (e) => { e.stopPropagation(); askRevoke(d); };
        wrap.append(x);
      }
      box.append(wrap);
    }
    return box;
  }

  function tabs() {
    const box = el("div", "sv-tabs");
    box.setAttribute("role", "tablist");
    const defs = [
      ["projects", t("Projects"), projects?.length],
      ["inbox", t("Inbox"), inbox?.length],
      ["library", t("Library"), library?.length],
    ];
    for (const [id, name, n] of defs) {
      const b = el("button", "sv-tab" + (tab === id ? " on" : ""));
      b.type = "button";
      b.setAttribute("role", "tab");
      b.setAttribute("aria-selected", String(tab === id));
      b.append(el("span", "", name));
      if (n) b.append(el("em", "", String(n)));
      b.onclick = () => { tab = id; tabErr = ""; draw(); };
      box.append(b);
    }
    return box;
  }

  function empty(title, sub) {
    const e = el("div", "empty-state");
    e.append(el("b", "", title), el("span", "", sub));
    return e;
  }

  function projectRows() {
    const list = (projects || []).filter((p) => !device || p.device === device);
    if (!list.length) {
      return empty(
        projects?.length ? t("No project of this computer's") : t("No projects on the server yet"),
        projects?.length ? t("Its conversations show up here once it pushes them.") : t("Push this computer's conversations to see them here."),
      );
    }
    const box = el("div", "list sm-group");
    for (const p of list) {
      const k = projKey(p);
      const isOpen = open.has(k);
      const row = el("div", "row sv-proj");
      row.tabIndex = 0;
      row.setAttribute("role", "button");
      row.setAttribute("aria-expanded", String(isOpen));
      const caret = el("span", "sv-caret" + (isOpen ? " on" : ""));
      caret.append(svg("M7 4l4 4-4 4", 11, 1.6));
      const who = el("div", "who");
      who.append(
        el("div", "name", p.name || baseName(p.key) || p.key),
        el("div", "sub", [device ? "" : deviceName(p.device), t(p.sessions === 1 ? "{n} conversation" : "{n} conversations", { n: p.sessions || 0 }), p.path || p.key].filter(Boolean).join(" · ")),
      );
      const agents = el("span", "sv-agents");
      for (const a of (p.agents || []).slice(0, 4)) agents.append(icon(a));
      const share = el("button", "text sv-proj-share", t("Share"));
      share.type = "button";
      share.title = t("Share {name}", { name: p.name || p.key });
      share.onclick = (e) => { e.stopPropagation(); askShare("project", [{ device: p.device, key: p.key }], p.name || p.key, p.device); };
      row.append(caret, who, agents, share);
      row.onclick = () => unfold(p);
      row.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); unfold(p); } };
      box.append(row);
      if (isOpen) {
        const sessions = sessionsOf.get(k);
        if (sessions === undefined) {
          const wait = el("div", "sv-sess sv-sess-wait");
          wait.append(el("span", "skeleton sk-line"));
          box.append(wait);
        } else if (sessions === null) {
          box.append(el("div", "sv-sess sv-sess-wait", t("Its conversations couldn't be read.")));
        } else if (!sessions.length) {
          box.append(el("div", "sv-sess sv-sess-wait", t("No conversations in this project.")));
        } else {
          for (const s of sessions) box.append(sessionRow(s, p.device));
        }
      }
    }
    return box;
  }

  function sessionRow(s, deviceID) {
    const row = el("div", "row sv-sess");
    const go = el("button", "sv-sess-open");
    go.type = "button";
    go.title = t("Read the conversation");
    const who = el("div", "who");
    who.append(
      el("div", "name", s.title || s.key),
      el("div", "sub", [t(s.turns === 1 ? "{n} turn" : "{n} turns", { n: s.turns || 0 }), s.last ? ago(s.last) : ""].filter(Boolean).join(" · ")),
    );
    go.append(icon(s.agent), who);
    go.onclick = () => showSession(s, deviceID);
    const save = el("button", "text sv-sess-act", t("Save"));
    save.type = "button";
    save.title = t("Save this conversation as a file");
    save.onclick = (e) => { e.stopPropagation(); saveSession(deviceID, s.agent, s.key); };
    const share = el("button", "text sv-sess-act", t("Share"));
    share.type = "button";
    share.onclick = (e) => { e.stopPropagation(); askShare("session", [{ device: deviceID, key: s.agent + ":" + s.key }], s.title || s.key, deviceID); };
    row.append(go, save, share);
    return row;
  }

  function inboxRows() {
    if (tabErr) return empty(t("The inbox couldn't be read."), tabErr);
    const list = inbox || [];
    if (!list.length) return empty(t("Nothing has been shared to this computer yet."), t("When another of your computers sends a project or a conversation, it appears here."));
    const box = el("div", "list sv-inbox");
    for (const d of list) {
      const card = el("div", "sv-delivery" + (d.acked_at ? " done" : ""));
      const top = el("div", "sv-delivery-top");
      const kind = el("span", "sv-kind", t(d.kind === "project" ? "Project" : d.kind === "session" ? "Conversation" : d.kind === "library" ? "Library item" : d.kind));
      const who = el("div", "who");
      who.append(
        el("div", "name", d.title || d.item_key),
        el("div", "sub", [t("From {name}", { name: d.from_name || d.from_device || t("another computer") }), ago(d.created_at), d.acked_at ? t("Done") : ""].filter(Boolean).join(" · ")),
      );
      top.append(kind, who);
      card.append(top);
      if (d.note) card.append(el("p", "sv-note-text", d.note));
      if (d.project) {
        card.append(el("div", "sv-delivery-meta", t(d.project.sessions === 1 ? "{n} conversation" : "{n} conversations", { n: d.project.sessions || 0 }) + (d.project.path ? " · " + d.project.path : "")));
      } else if (d.sessions?.length) {
        const names = el("div", "sv-delivery-meta");
        names.textContent = d.sessions.slice(0, 5).map((s) => s.title || s.key).join(" · ");
        if (d.sessions.length > 5) names.textContent += " …";
        card.append(names);
      } else if (d.library) {
        card.append(el("div", "sv-delivery-meta", [d.library.kind, d.library.version].filter(Boolean).join(" · ")));
      }
      const bar = el("div", "sv-delivery-bar");
      if (d.kind === "library" && d.library) {
        const save = el("button", "text", t("Save as JSON"));
        save.type = "button";
        save.onclick = () => saveLibrary(d.library);
        bar.append(save);
      } else if (d.sessions?.length) {
        const save = el("button", "text", d.sessions.length === 1 ? t("Save") : t("Save all"));
        save.type = "button";
        save.onclick = () => saveDelivery(d);
        bar.append(save);
      }
      if (!d.acked_at) {
        const done = el("button", "text", t("Done"));
        done.type = "button";
        done.onclick = () => ack(d);
        bar.append(done);
      }
      if (bar.childElementCount) {
        bar.append(el("span", "grow"));
        card.append(bar);
      }
      box.append(card);
    }
    return box;
  }

  function libraryRows() {
    if (tabErr) return empty(t("The library couldn't be read."), tabErr);
    const list = library || [];
    if (!list.length) return empty(t("The server's library is empty."), t("Skills, MCP servers and prompts kept on the server appear here for every computer."));
    const box = el("div", "list sv-library");
    for (const item of list) {
      const row = el("div", "row sv-lib");
      const who = el("div", "who");
      who.append(
        el("div", "name", item.name),
        el("div", "sub", [t(item.kind === "skill" ? "Skill" : item.kind === "mcp" ? "MCP server" : item.kind === "prompt" ? "Prompt" : item.kind === "knowledge" ? "Knowledge" : item.kind), item.version, item.source, item.description].filter(Boolean).join(" · ")),
      );
      const save = el("button", "text", t("Save as JSON"));
      save.type = "button";
      save.title = t("Save this item as a file");
      save.onclick = (e) => { e.stopPropagation(); saveLibrary(item); };
      const share = el("button", "text", t("Share"));
      share.type = "button";
      share.onclick = (e) => { e.stopPropagation(); askShare("library", [{ device: "", key: item.id }], item.name, ""); };
      row.append(who, save, share);
      box.append(row);
    }
    return box;
  }

  function body() {
    if (!data?.connected) return setupCard();
    const wrap = el("div", "sm-body sv-body");
    const off = offlineBar();
    if (off) wrap.append(off);
    wrap.append(deviceBar(), tabs());
    if (tabErr && tab === "projects") wrap.append(empty(t("The projects couldn't be read."), tabErr));
    else if (tab === "projects") wrap.append(projectRows());
    else if (tab === "inbox") wrap.append(inboxRows());
    else wrap.append(libraryRows());
    return wrap;
  }

  function skeleton() {
    const box = el("div", "list sm-group");
    for (let i = 0; i < 6; i++) { const r = el("div", "row"); r.append(el("span", "skeleton sk-line")); box.append(r); }
    return box;
  }

  function draw() {
    if (!page) return;
    if (failed) {
      const e = empty(t("The Server page couldn't read this computer's link."), failed);
      page.replaceChildren(e);
      return;
    }
    if (!data) {
      const h = el("div", "usage-head sm-head");
      h.append(el("span", "sv-title", t("Server")));
      page.replaceChildren(h, skeleton());
      return;
    }
    if (!data.connected) {
      page.replaceChildren(setupCard());
      return;
    }
    page.replaceChildren(head(), body());
  }

  // a computer is signed out of the account through the server's own
  // device list; this page's link is its own, so the current one is not
  ctx.slots.add("page", {
    key: "server",
    title: "Server",
    mount(main) { page = main; },
    open: () => load(),
    relang: () => { if (data || failed) draw(); },
  });
});
