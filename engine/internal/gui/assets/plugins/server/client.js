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
  let syncView = null;
  let agentOn = false;
  let projects = null, inbox = null, library = null;
  let tabErr = ""; // the listed tab's last failure
  let device = ""; // the computer whose projects are shown ("" for all)
  let open = new Set(); // the projects unfolded, by "device\nkey"
  let sessionsOf = new Map(); // "device\nproject" → the project's sessions
  let busy = false;
  let formErr = "";
  let serverInfo = null; // what the setup card learned about the address typed
  let infoErr = "";
  let admin = null; // the administrator's accounts, once asked for
  let adminErr = "";
  let knowledge = null; // the last knowledge search's answer
  let knowledgeQ = ""; // the text being searched for
  let knowledgeErr = "";
  let knowledgeBusy = false;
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
    if (data && !data.connected) { projects = inbox = library = admin = null; draw(); return; }
    await refresh();
  }

  // refresh reads the three lists together: whichever answers is shown,
  // and a server that went away is the state's Offline, not a red page.
  async function refresh() {
    tabErr = "";
    const [p, i, l, cf, ag] = await Promise.allSettled([
      api("server-link/projects"),
      api("server-link/inbox"),
      api("server-link/library"),
      api("server-link/conflicts"),
      api("device-agent"),
    ]);
    syncView = cf.status === "fulfilled" ? cf.value : null;
    agentOn = ag.status === "fulfilled" ? !!ag.value.enabled : false;
    projects = p.status === "fulfilled" ? p.value.projects || [] : null;
    inbox = i.status === "fulfilled" ? i.value.deliveries || [] : null;
    library = l.status === "fulfilled" ? l.value.items || [] : null;
    if (["projects", "inbox", "library"].includes(tab)) {
      const e = { projects: p, inbox: i, library: l }[tab];
      tabErr = e.status === "rejected" ? e.reason?.message || String(e.reason) : "";
    }
    draw();
    if (tab === "admin" && data?.admin && !admin && !adminErr) loadAdmin();
  }

  // checkServer asks the address typed what it is, before a password is
  // typed: its release, and whether it takes new accounts at all.
  async function checkServer() {
    infoErr = "";
    try {
      serverInfo = await api("server-link/info?url=" + encodeURIComponent(form.url));
    } catch (e) {
      serverInfo = null;
      infoErr = e?.message || String(e);
    }
    if (serverInfo && !serverInfo.registration) form.register = false;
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

  // askPush shows what a push would take before anything leaves the
  // computer: the folders and how many conversations changed in each, all
  // ticked, and the user takes folders out of it.
  async function askPush(all) {
    if (busy) return;
    busy = true;
    status(t("Working out what to send…"));
    draw();
    let plan;
    try {
      plan = await api("server-link/plan?all=" + (all ? 1 : 0));
    } catch (e) {
      busy = false;
      status(t("Couldn't work out what to send: {error}", { error: e?.message || String(e) }), "err");
      draw();
      return;
    }
    busy = false;
    draw();
    if (!plan.sessions) {
      status(t(all ? "There is nothing to send" : "Nothing new to send"), "ok");
      return;
    }
    const chosen = new Set((plan.projects || []).map((p) => p.key));
    const ed = el("div", "list sv-sheet sv-plan");
    ed.append(el("b", "sv-sheet-title", t(all ? "Push everything" : "Push what changed")));
    ed.append(el("p", "sv-sheet-sub", t("Choose the projects to send. Conversations are redacted before they leave this computer.")));
    const total = el("p", "sv-plan-total");
    const count = () => {
      let n = 0, bytes = 0;
      for (const p of plan.projects || []) {
        if (chosen.has(p.key)) { n += p.sessions; bytes += p.bytes; }
      }
      total.textContent = t("{n} conversations · {size}", { n, size: fmtBytes(bytes) });
      send.disabled = !n;
    };
    const boxes = [];
    for (const p of plan.projects || []) {
      const lab = el("label", "sv-dev-pick sv-plan-row");
      const c = el("input", "sm-check");
      c.type = "checkbox";
      c.checked = true;
      c.onchange = () => { c.checked ? chosen.add(p.key) : chosen.delete(p.key); count(); };
      boxes.push(c);
      const who = el("span", "who");
      who.append(
        el("span", "name", p.name || baseName(p.key) || p.key),
        el("span", "note", [t(p.sessions === 1 ? "{n} conversation" : "{n} conversations", { n: p.sessions }), fmtBytes(p.bytes), p.key].filter(Boolean).join(" · ")),
      );
      lab.append(c, who);
      ed.append(lab);
    }
    ed.append(total);
    const bar = el("div", "bar");
    const allBtn = el("button", "text", t("All"));
    allBtn.type = "button";
    allBtn.onclick = () => { (plan.projects || []).forEach((p) => chosen.add(p.key)); boxes.forEach((c) => (c.checked = true)); count(); };
    const none = el("button", "text", t("None"));
    none.type = "button";
    none.onclick = () => { chosen.clear(); boxes.forEach((c) => (c.checked = false)); count(); };
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const send = el("button", "text primary", t("Send"));
    send.type = "button";
    send.onclick = async (e) => {
      e.stopPropagation();
      send.disabled = true;
      send.classList.add("busy");
      closeModal();
      await push(all, [...chosen]);
    };
    bar.append(allBtn, none, el("span", "grow"), cancel, send);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    count();
    cancel.focus({ preventScroll: true });
  }

  async function push(all, projects) {
    if (busy) return;
    busy = true;
    status(t("Pushing this computer's conversations…"));
    draw();
    try {
      const out = await api("server-link/push", { all: !!all, projects: projects || [] });
      const parts = [
        out.sessions ? t(out.sessions === 1 ? "Sent {n} conversation" : "Sent {n} conversations", { n: out.sessions }) : t("Nothing new to send"),
        out.unchanged ? t("{n} already there", { n: out.unchanged }) : "",
        out.skipped ? t("{n} skipped", { n: out.skipped }) : "",
      ].filter(Boolean);
      const failed = out.failed || [];
      if (failed.length) {
        // the server stored the rest; say which ones it would not take, so
        // they are not silently missing from the next look at the server
        const first = failed[0];
        const who = [first.agent, first.key].filter(Boolean).join(" · ") || first.kind;
        parts.push(t(failed.length === 1 ? "{n} not stored ({who}: {why})" : "{n} not stored ({who}: {why}, and more)", {
          n: failed.length, who, why: first.reason,
        }));
        status(parts.join(" · "), "err");
      } else {
        status(parts.join(" · "), "ok");
      }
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
      admin = null;
      adminErr = "";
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

  // askCarry writes a conversation the server holds into an agent installed
  // here, as a new session of its own store, so it opens where the agent
  // lists its sessions.
  async function askCarry(s, deviceID) {
    let agents = [];
    try {
      agents = (await api("server-link/carry/targets")).agents || [];
    } catch (e) {
      status(t("Couldn't see which agents are installed: {error}", { error: e?.message || String(e) }), "err");
      return;
    }
    const ed = el("div", "list sv-sheet");
    ed.append(el("b", "sv-sheet-title", t("Carry “{name}” into an agent", { name: s.title || s.key })));
    ed.append(el("p", "sv-sheet-sub", t("It is written into that agent's own store here as a new session, in the conversation's folder.")));
    if (!agents.length) {
      ed.append(el("div", "empty-state", t("No agent here can take it yet.")));
    }
    for (const a of agents) {
      const b = el("button", "text", a);
      b.type = "button";
      b.onclick = async () => {
        b.disabled = true;
        try {
          const out = await api("server-link/save", { device: deviceID, agent: s.agent, key: s.key, to: a });
          status(t("Carried into {agent}: {path}", { agent: a, path: out.path }), "ok");
          closeModal();
        } catch (e) {
          status(t("Couldn't carry it: {error}", { error: e?.message || String(e) }), "err");
          b.disabled = false;
        }
      };
      ed.append(b);
    }
    const close = el("button", "text", t("Close"));
    close.type = "button";
    close.onclick = () => closeModal();
    const bar = el("div", "bar");
    bar.append(el("span", "grow"), close);
    ed.append(bar);
    openModal(ed);
  }

  async function saveDelivery(d) {
    try {
      // what this computer already has is shown before anything is written
      const pv = await api("server-link/inbox/preview?id=" + encodeURIComponent(d.id));
      const p = pv.preview || {};
      if (p.conflicts) {
        askSaveConflicts(d, p);
        return;
      }
      await doSaveDelivery(d);
    } catch (e) {
      status(t("Couldn't save it: {error}", { error: e?.message || String(e) }), "err");
    }
  }

  async function doSaveDelivery(d) {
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

  // askSaveConflicts says what taking a delivery would replace here, and
  // lets the user go on anyway; nothing is written until they do.
  function askSaveConflicts(d, p) {
    const ed = el("div", "list sv-sheet sv-conflicts");
    ed.append(el("b", "sv-sheet-title", t("Some of this is already here")));
    ed.append(el("p", "sv-sheet-sub", t("Taking it writes over what this computer has under the same name.")));
    conflictsInto(ed, [p]);
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "text primary", t("Take it anyway"));
    go.type = "button";
    go.onclick = async (e) => {
      e.stopPropagation();
      closeModal();
      await doSaveDelivery(d);
    };
    bar.append(el("span", "grow"), cancel, go);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    cancel.focus({ preventScroll: true });
  }

  // conflictsInto writes a preview's conflicts as lines: what it is, where,
  // and what is there already.
  function conflictsInto(ed, items) {
    for (const it of items) {
      for (const c of it.conflicts || []) {
        const what = c.what === "project" ? t("Project") : c.what === "session" ? t("Conversation") : t("Library item");
        ed.append(el("div", "sv-conflict", [what, c.key, c.detail].filter(Boolean).join(" · ")));
      }
      if (it.replace) ed.append(el("div", "sv-conflict", t("{n} conversations would be written over", { n: it.replace })));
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

  // ---------- knowledge ----------
  // The server's knowledge base: chunks of the conversations and documents it
  // was given, searched by words, or by vector when the server has an
  // embeddings provider.
  async function searchKnowledge() {
    const q = knowledgeQ.trim();
    if (!q) {
      knowledge = null;
      knowledgeErr = "";
      draw();
      return;
    }
    knowledgeBusy = true;
    knowledgeErr = "";
    draw();
    try {
      knowledge = await api("server-link/knowledge/search?q=" + encodeURIComponent(q) + "&limit=20");
    } catch (e) {
      knowledgeErr = e?.message || String(e);
      knowledge = null;
    }
    knowledgeBusy = false;
    draw();
  }

  async function addKnowledge(s, deviceID) {
    const name = s.title || s.key;
    try {
      const out = await api("server-link/knowledge/session", {
        device: deviceID, agent: s.agent, key: s.key, name: s.title || "",
      });
      status(t("Added {n} knowledge chunk from “{name}”", { n: out.added, name }), "ok");
    } catch (e) {
      status(t("Couldn't add it to the knowledge base: {error}", { error: e?.message || String(e) }), "err");
    }
  }

  // askKnowledge offers the two ways a conversation becomes knowledge: kept
  // as it is, or written up by the server's own model, which the user then
  // edits and saves to the library.
  function askKnowledge(s, deviceID) {
    const ed = el("div", "list sv-sheet");
    ed.append(el("b", "sv-sheet-title", t("Knowledge from this conversation")));
    ed.append(el("p", "sv-sheet-sub", t("Keep it as it is, or have the server's model write one document from it. Nothing is stored until you save.")));
    const instr = el("input", "set-field");
    instr.type = "text";
    instr.placeholder = t("Instructions for the model (optional)");
    ed.append(instr);
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const add = el("button", "text", t("Add as it is"));
    add.type = "button";
    add.onclick = () => { addKnowledge(s, deviceID); closeModal(); };
    const write = el("button", "text primary", t("Write a document"));
    write.type = "button";
    write.onclick = () => {
      write.disabled = true;
      write.classList.add("busy");
      generateKnowledge(s, deviceID, instr.value.trim());
    };
    bar.append(el("span", "grow"), cancel, add, write);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    instr.focus({ preventScroll: true });
  }

  async function generateKnowledge(s, deviceID, instructions) {
    status(t("The server's model is writing a document…"));
    try {
      const out = await api("server-link/knowledge/extract", {
        device: deviceID, agent: s.agent, key: s.key, kind: "knowledge",
        name: s.title || "", instructions,
      });
      showDraft(out);
    } catch (e) {
      status(t("The document couldn't be written: {error}", { error: e?.message || String(e) }), "err");
    }
  }

  function showDraft(out) {
    const ed = el("div", "list sv-sheet sv-draft-sheet");
    ed.append(el("b", "sv-sheet-title", t("Review the document")));
    const name = el("input", "set-field");
    name.type = "text";
    name.value = out.name || "";
    name.placeholder = t("Name");
    const desc = el("input", "set-field");
    desc.type = "text";
    desc.value = out.description || "";
    desc.placeholder = t("Description");
    const text = el("textarea", "set-field sv-draft");
    text.value = out.text || "";
    ed.append(name, desc, text);
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const save = el("button", "text primary", t("Save to library"));
    save.type = "button";
    save.onclick = async () => {
      save.disabled = true;
      save.classList.add("busy");
      const docName = name.value.trim() || t("Knowledge");
      const source = out.sources?.[0] ? `${out.sources[0].agent}:${out.sources[0].key}` : "";
      try {
        await api("server-link/library/put", {
          item: {
            kind: "knowledge", name: docName, description: desc.value.trim(),
            source: source ? t("Model, from {source}", { source }) : t("Model"),
            payload: { text: text.value, sources: out.sources || [] },
          },
        });
        await api("server-link/knowledge/ingest", {
          docs: [{ kind: "knowledge", name: docName, text: text.value }],
        });
        status(t("Saved “{name}” to the library and the knowledge base", { name: docName }), "ok");
        closeModal();
        if (tab === "library") refresh();
      } catch (e) {
        status(t("Couldn't save the document: {error}", { error: e?.message || String(e) }), "err");
        save.disabled = false;
        save.classList.remove("busy");
      }
    };
    bar.append(el("span", "grow"), cancel, save);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    text.focus({ preventScroll: true });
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
    const timeline = el("button", "text", t("Merged timeline"));
    timeline.type = "button";
    timeline.title = t("Read this conversation as every computer holds it, merged");
    timeline.onclick = () => openTimeline(s.agent, s.key, s.title || s.key);
    const carry = el("button", "text", t("Carry into an agent"));
    carry.type = "button";
    carry.title = t("Write this conversation into an agent's own store on this computer");
    carry.onclick = () => askCarry(s, deviceID);
    const save = el("button", "text", t("Save"));
    save.type = "button";
    save.onclick = () => saveSession(deviceID, s.agent, s.key);
    const share = el("button", "text", t("Share"));
    share.type = "button";
    share.onclick = () => askShare("session", [{ device: deviceID, key: s.agent + ":" + s.key }], s.title || s.key, deviceID);
    const kb = el("button", "text", t("Knowledge"));
    kb.type = "button";
    kb.title = t("Keep this conversation in the server's knowledge base");
    kb.onclick = () => askKnowledge(s, deviceID);
    const close = el("button", "text", t("Close"));
    close.type = "button";
    close.onclick = () => closeModal();
    bar.append(el("span", "grow"), timeline, carry, save, share, kb, close);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    close.focus({ preventScroll: true });
  }

  // openTimeline reads one conversation as every computer of the account
  // holds it. The server merges the copies for this read only: the shared
  // messages appear once, then each computer's own continuation, labelled.
  async function openTimeline(agent, key, title) {
    status(t("Merging the copies…"));
    let tl;
    try {
      tl = await api("server-link/timeline?agent=" + encodeURIComponent(agent) + "&key=" + encodeURIComponent(key));
    } catch (e) {
      status(t("Couldn't merge the copies: {error}", { error: e?.message || String(e) }), "err");
      return;
    }
    const ed = el("div", "list sv-sheet sv-read sv-timeline");
    const head = el("div", "sv-read-head");
    const who = el("div", "who");
    who.append(el("div", "name", tl.title || title || key));
    const meta = [t(tl.copies?.length === 1 ? "{n} computer" : "{n} computers", { n: (tl.copies || []).length })];
    if (tl.diverged) meta.push(t("{n} shared, then each computer's own messages", { n: tl.shared }));
    else meta.push(t("Every computer holds the same conversation"));
    if (!tl.complete) meta.push(t("Some text was not kept"));
    who.append(el("div", "sub", meta.join(" · ")));
    head.append(who);
    ed.append(head);
    const copies = el("div", "sv-timeline-copies");
    for (const c of tl.copies || []) {
      const chip = el("span", "sv-chip");
      chip.append(el("b", "", c.device_name || deviceName(c.device)), el("span", "", t(c.parts === 1 ? "{n} message" : "{n} messages", { n: c.parts })));
      copies.append(chip);
    }
    ed.append(copies);
    const body = el("div", "sv-read-body");
    if (!(tl.parts || []).length) body.append(el("div", "empty-state", t("This conversation's text wasn't kept.")));
    for (const p of tl.parts || []) {
      const row = el("div", "sv-part " + (p.role || ""));
      const label = p.role === "user" ? t("You") : p.role === "assistant" ? t("Agent") : p.role === "tool" ? (p.name || t("Tool")) : t("Context");
      const line = el("div", "sv-part-who");
      line.append(el("span", "", label));
      if (p.device) line.append(el("span", "sv-branch", deviceName(p.device)));
      row.append(line);
      const txt = el("div", "sv-part-text", p.text || "");
      if (p.kind === "tool_use" || p.kind === "tool_result") txt.classList.add("sv-tool");
      row.append(txt);
      body.append(row);
    }
    ed.append(body);
    const close = el("button", "text", t("Close"));
    close.type = "button";
    close.onclick = () => closeModal();
    const bar = el("div", "bar");
    bar.append(el("span", "grow"), close);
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
    // what each computer would take, asked first: a project that meets one
    // of the same name there is shown before it is sent
    const send = async () => {
      try {
        const out = await api("server-link/share", { kind, items, targets: [...chosen], note: note.value.trim() });
        closeModal();
        status(t(out.deliveries === 1 ? "Sent to {n} computer" : "Sent to {n} computers", { n: out.deliveries }), "ok");
        if (inbox) refresh();
      } catch (err) {
        status(t("Couldn't send it: {error}", { error: err?.message || String(err) }), "err");
      }
    };
    go.onclick = async (e) => {
      e.stopPropagation();
      go.disabled = true;
      go.classList.add("busy");
      try {
        const pv = await api("server-link/share/preview", { kind, items, targets: [...chosen] });
        const conflicts = (pv.devices || []).reduce((n, d) => n + (d.conflicts || 0), 0);
        if (!conflicts) {
          await send();
          return;
        }
        closeModal();
        askConflicts(pv, send);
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

  // askConflicts is the share preview: what would land where, and what is
  // there already, with sending anyway still the user's call.
  function askConflicts(pv, send) {
    const ed = el("div", "list sv-sheet sv-conflicts");
    ed.append(el("b", "sv-sheet-title", t("Some of this is already on those computers")));
    ed.append(el("p", "sv-sheet-sub", t("Sending it anyway replaces or adds to what is there.")));
    for (const d of pv.devices || []) {
      if (!d.conflicts) continue;
      ed.append(el("div", "sv-conflict-dev", d.name || d.device_id));
      conflictsInto(ed, d.items || []);
      const bits = [t(d.sessions === 1 ? "{n} conversation" : "{n} conversations", { n: d.sessions || 0 }), fmtBytes(d.bytes || 0)];
      ed.append(el("div", "sv-conflict-sum", bits.join(" · ")));
    }
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "text primary", t("Send anyway"));
    go.type = "button";
    go.onclick = async (e) => {
      e.stopPropagation();
      go.disabled = true;
      go.classList.add("busy");
      await send();
    };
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
    url.oninput = () => { form.url = url.value.trim(); serverInfo = null; infoErr = ""; };
    url.onblur = () => { if (form.url && !serverInfo) checkServer(); };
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
    if (infoErr) inner.append(el("div", "sv-err", infoErr));
    if (serverInfo) {
      const bits = [
        serverInfo.version ? t("server {v}", { v: serverInfo.version }) : "",
        serverInfo.registration ? t("takes new accounts") : t("accounts are made by its administrator"),
      ].filter(Boolean);
      inner.append(el("div", "sv-info", bits.join(" · ")));
    }
    const bar = el("div", "sv-setup-bar");
    const go = el("button", "text primary sv-primary", form.register ? t("Create the account and connect") : t("Connect"));
    go.type = "button";
    go.disabled = busy || !form.url || !form.username || !form.password;
    go.onclick = () => connect(form.register);
    bar.append(go);
    // a server with registration closed says so before a password is typed
    if (!serverInfo || serverInfo.registration) {
      const reg = el("button", "text", form.register ? t("Sign in to an account instead") : t("Create a new account on this server"));
      reg.type = "button";
      reg.onclick = () => { form.register = !form.register; formErr = ""; draw(); };
      bar.append(reg);
    }
    inner.append(bar);
    inner.append(el("p", "sv-setup-foot", t("The address is where the server was put, such as http://127.0.0.1:17640 on your own computer or https://agentferry.example.com online.")));
    card.append(inner);
    return card;
  }

  // statusCapsule is the page's one glance at the link: connected, offline
  // (the link is kept until the server answers again), or not signed in.
  function statusCapsule() {
    const st = data?.state || (data?.connected ? "connected" : "signed-out");
    const label = st === "offline" ? t("Offline") : st === "connected" ? t("Connected") : t("Not connected");
    const cap = el("span", "sv-cap " + (st === "offline" ? "warn" : st === "connected" ? "ok" : ""));
    cap.setAttribute("role", "status");
    cap.append(el("i", "sv-cap-dot"), el("span", "", label));
    const bits = [
      data?.server_version ? t("server {v}", { v: data.server_version }) : "",
      data?.protocol ? t("protocol {n}", { n: data.protocol }) : "",
    ].filter(Boolean);
    if (bits.length) cap.title = bits.join(" · ");
    return cap;
  }

  function head() {
    const h = el("div", "usage-head sm-head sv-head");
    const who = el("div", "sv-head-who");
    who.append(el("span", "sv-title", t("Server")), el("span", "sv-addr", hostOf(data.url)), statusCapsule());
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
      ], "new", (v) => askPush(v === "all"), t("Push"), "sv-menu", "right");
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

  function showConflicts() {
    const ed = el("div", "list sv-sheet sv-conflicts");
    ed.append(el("b", "sv-sheet-title", t("Compare conflicts")));
    ed.append(el("p", "sv-sheet-sub", t("The two copies stay as they are. Nothing is overwritten.")));
    for (const c of syncView?.conflicts || []) {
      const card = el("div", "sv-conflict");
      card.append(el("div", "name", [c.agent, c.key].filter(Boolean).join(" · ")));
      const a = el("div", "");
      a.append(el("b", "", c.device_a || ""), el("div", "", c.title_a || ""), el("pre", "", c.body_a || c.excerpt_a || ""));
      const b = el("div", "");
      b.append(el("b", "", c.device_b || ""), el("div", "", c.title_b || ""), el("pre", "", c.body_b || c.excerpt_b || ""));
      card.append(a, b);
      const merge = el("button", "text", t("Merged timeline"));
      merge.type = "button";
      merge.onclick = () => openTimeline(c.agent, c.key, [c.agent, c.key].filter(Boolean).join(" · "));
      card.append(merge);
      ed.append(card);
    }
    const close = el("button", "text", t("Close"));
    close.type = "button";
    close.onclick = () => closeModal();
    const bar = el("div", "bar");
    bar.append(el("span", "grow"), close);
    ed.append(bar);
    openModal(ed);
  }

  // showFailures is the server's dead letters: items a push carried that it
  // would not store, kept after the push's own answer is gone.
  async function showFailures() {
    if (busy) return;
    busy = true;
    status(t("Reading what the server did not store…"));
    draw();
    let out;
    try {
      out = await api("server-link/failures?limit=100");
    } catch (e) {
      busy = false;
      status(t("Couldn't read the failed items: {error}", { error: e?.message || String(e) }), "err");
      draw();
      return;
    }
    busy = false;
    draw();
    const list = out.failures || [];
    const ed = el("div", "list sv-sheet sv-conflicts");
    ed.append(el("b", "sv-sheet-title", t("Not stored by the server")));
    ed.append(el("p", "sv-sheet-sub", t("Items a push carried that the server would not take. They are still on the computer that sent them.")));
    if (!list.length) ed.append(el("p", "hint", t("Nothing was refused.")));
    for (const f of list) {
      const row = el("div", "sv-conflict");
      row.append(el("div", "name", [f.kind, f.agent, f.key].filter(Boolean).join(" · ")));
      row.append(el("div", "", f.reason));
      const bits = [f.device ? deviceName(f.device) : "", f.at ? ago(f.at) : ""].filter(Boolean);
      if (bits.length) row.append(el("div", "note", bits.join(" · ")));
      ed.append(row);
    }
    const close = el("button", "text", t("Close"));
    close.type = "button";
    close.onclick = () => closeModal();
    const bar = el("div", "bar");
    bar.append(el("span", "grow"), close);
    ed.append(bar);
    openModal(ed);
  }

  function askDeviceRun() {
    const ed = el("div", "editor");
    ed.append(el("b", "", t("Confirm this run on this computer")));
    ed.append(el("p", "hint", t("The device agent runs a task only after this confirmation, and only while it is on.")));
    const kind = el("input", "set-field");
    kind.placeholder = t("Kind");
    const idem = el("input", "set-field");
    idem.placeholder = t("Idempotency");
    const secret = el("input", "set-field");
    secret.type = "password";
    secret.placeholder = t("Secret");
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "primary", t("Execute"));
    go.type = "button";
    go.onclick = async () => {
      try {
        await api("device-agent/run", {
          confirm: true, secret: secret.value, kind: kind.value.trim(), idempotency: idem.value.trim(),
          id: idem.value.trim(), signature: "", dangerous: false,
        });
        status(t("Execute"), "ok");
        closeModal();
      } catch (e) { status(e.message, "err"); }
    };
    bar.append(el("span", "grow"), cancel, go);
    ed.append(kind, idem, secret, bar);
    openModal(ed);
  }

  function deviceBar() {
    const box = el("div", "sv-devices");
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", t("Computers"));
    const sw = el("label", "pj-switch-carry");
    const boxIn = el("input");
    boxIn.type = "checkbox";
    boxIn.checked = agentOn;
    boxIn.onchange = async () => {
      try {
        const out = await api("device-agent", { enabled: boxIn.checked });
        agentOn = !!out.enabled;
        draw();
      } catch (e) { status(e.message, "err"); boxIn.checked = agentOn; }
    };
    sw.append(boxIn, el("span", "who", t("Run tasks on this computer")));
    box.append(sw);
    if (!agentOn) box.append(el("p", "hint", t("The device agent is off. This computer does not run tasks until you turn that on here.")));
    else {
      const run = el("button", "text", t("Execute"));
      run.type = "button";
      run.title = t("Confirm this run on this computer");
      run.onclick = () => askDeviceRun();
      box.append(run);
    }
    if (syncView) {
      const when = syncView.watermark && !String(syncView.watermark).startsWith("0001") ? syncView.watermark : "";
      const n = (syncView.conflicts || []).length;
      const line = el("p", "hint", t("Sync watermark") + (when ? " · " + when : "") + " · " + n);
      if (n) {
        const cmp = el("button", "text", t("Compare conflicts"));
        cmp.type = "button";
        cmp.onclick = () => showConflicts();
        line.append(" ", cmp);
      }
      box.append(line);
    }
    const refused = el("button", "text", t("Not stored"));
    refused.type = "button";
    refused.title = t("What the server would not store from this account's pushes");
    refused.onclick = () => showFailures();
    box.append(refused);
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
      const bits = [
        d.current ? t("This computer") : d.platform || "",
        d.sessions ? t(d.sessions === 1 ? "{n} conversation" : "{n} conversations", { n: d.sessions }) : "",
        d.last_push ? t("Pushed {when}", { when: ago(d.last_push) }) : "",
        d.last_seen_at ? ago(d.last_seen_at) : "",
      ].filter(Boolean);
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
    if (data?.admin) defs.push(["admin", t("Administration"), admin?.accounts?.length]);
    for (const [id, name, n] of defs) {
      const b = el("button", "sv-tab" + (tab === id ? " on" : ""));
      b.type = "button";
      b.setAttribute("role", "tab");
      b.setAttribute("aria-selected", String(tab === id));
      b.append(el("span", "", name));
      if (n) b.append(el("em", "", String(n)));
      b.onclick = () => {
        tab = id;
        tabErr = "";
        if (id === "admin" && !admin && !adminErr) loadAdmin();
        draw();
      };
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
      el("div", "sub", [t(s.turns === 1 ? "{n} turn" : "{n} turns", { n: s.turns || 0 }), shownWhen(s)].filter(Boolean).join(" · ")),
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
    const kb = el("button", "text sv-sess-act", t("Knowledge"));
    kb.type = "button";
    kb.title = t("Keep this conversation in the server's knowledge base");
    kb.onclick = (e) => { e.stopPropagation(); askKnowledge(s, deviceID); };
    row.append(go, save, share, kb);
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
    const box = el("div", "list sv-library");
    // the knowledge base's search sits above the items: it searches the
    // server's chunks, not the library's names
    const search = el("div", "sv-ksearch");
    const input = el("input", "set-field");
    input.type = "search";
    input.placeholder = t("Search the knowledge base");
    input.value = knowledgeQ;
    input.oninput = () => { knowledgeQ = input.value; };
    input.onkeydown = (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        searchKnowledge();
      }
    };
    const go = el("button", "text primary", t("Search"));
    go.type = "button";
    go.onclick = () => { knowledgeQ = input.value; searchKnowledge(); };
    search.append(input, go);
    box.append(search);
    if (knowledgeBusy) {
      box.append(el("div", "empty-state", t("Searching…")));
    } else if (knowledgeErr) {
      box.append(el("div", "empty-state", t("The knowledge base couldn't be searched: {error}", { error: knowledgeErr })));
    } else if (knowledge) {
      const hits = knowledge.results || [];
      if (!hits.length) {
        box.append(el("div", "empty-state", t("Nothing in the knowledge base matches “{q}”.", { q: knowledge.query })));
      } else {
        const what = el("div", "sv-ksub", t(knowledge.vector ? "{n} matches, compared as vectors" : "{n} matches, compared by words", { n: hits.length }));
        box.append(what);
        for (const h of hits) {
          const card = el("div", "sv-khit");
          const who = el("div", "who");
          who.append(
            el("div", "name", h.name || h.source_key || t("Knowledge")),
            el("div", "sub", [h.source_agent, h.source_key, h.score ? Math.round(h.score * 100) + "%" : ""].filter(Boolean).join(" · ")),
          );
          card.append(who, el("div", "sv-ktext", h.text || ""));
          box.append(card);
        }
      }
    }
    if (tabErr) {
      box.append(empty(t("The library couldn't be read."), tabErr));
      return box;
    }
    const list = library || [];
    if (!list.length) {
      box.append(empty(t("The server's library is empty."), t("Skills, MCP servers and prompts kept on the server appear here for every computer.")));
      return box;
    }
    for (const item of list) {
      const row = el("div", "row sv-lib");
      const who = el("div", "who");
      who.append(
        el("div", "name", item.name),
        el("div", "sub", [t(item.kind === "skill" ? "Skill" : item.kind === "mcp" ? "MCP server" : item.kind === "prompt" ? "Prompt" : item.kind === "knowledge" ? "Knowledge" : item.kind === "instruction" ? "Instruction" : item.kind === "subagent" ? "Subagent" : item.kind === "memory" ? "Memory" : item.kind), item.version, item.source, item.fingerprint, item.description].filter(Boolean).join(" · ")),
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

  // ---------- administration ----------
  // The server's accounts: only an administrator sees this tab, and the
  // server checks again on every call, so hiding it is a courtesy.
  async function loadAdmin() {
    adminErr = "";
    try {
      admin = await api("server-link/admin/accounts");
    } catch (e) {
      adminErr = e?.message || String(e);
      admin = null;
    }
    draw();
  }

  async function adminDo(path, body, okText) {
    try {
      const out = await api(path, body);
      status(okText, "ok");
      await loadAdmin();
      return { ok: true, out };
    } catch (e) {
      status(t("That didn't work: {error}", { error: e?.message || String(e) }), "err");
      return { ok: false };
    }
  }

  function askCreateAccount() {
    const ed = el("div", "list sv-sheet");
    ed.append(el("b", "sv-sheet-title", t("Make an account")));
    ed.append(el("p", "sv-sheet-sub", t("Its computers sign in with this name and password.")));
    const username = el("input", "set-field");
    username.type = "text";
    username.placeholder = t("Account name");
    const display = el("input", "set-field");
    display.type = "text";
    display.placeholder = t("Display name (optional)");
    const pass = el("input", "set-field");
    pass.type = "password";
    pass.autocomplete = "new-password";
    pass.placeholder = t("Password, at least 8 characters");
    const adminBox = el("label", "sv-dev-pick");
    const isAdmin = el("input", "sm-check");
    isAdmin.type = "checkbox";
    adminBox.append(isAdmin, el("span", "name", t("Administrator")));
    ed.append(username, display, pass, adminBox);
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "text primary", t("Make it"));
    go.type = "button";
    go.onclick = async (e) => {
      e.stopPropagation();
      go.disabled = true;
      go.classList.add("busy");
      const out = await adminDo("server-link/admin/create", {
        username: username.value.trim(), display_name: display.value.trim(),
        password: pass.value, admin: isAdmin.checked,
      }, t("Account {name} made", { name: username.value.trim() }));
      if (out.ok) closeModal();
      else { go.disabled = false; go.classList.remove("busy"); }
    };
    bar.append(el("span", "grow"), cancel, go);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    username.focus({ preventScroll: true });
  }

  function askResetPassword(a) {
    const ed = el("div", "list sv-sheet");
    ed.append(el("b", "sv-sheet-title", t("New password for {name}", { name: a.username })));
    ed.append(el("p", "sv-sheet-sub", t("Its computers keep their sign-ins.")));
    const pass = el("input", "set-field");
    pass.type = "password";
    pass.autocomplete = "new-password";
    pass.placeholder = t("Password, at least 8 characters");
    ed.append(pass);
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "text primary", t("Set it"));
    go.type = "button";
    go.onclick = async (e) => {
      e.stopPropagation();
      go.disabled = true;
      const out = await adminDo("server-link/admin/password", { id: a.id, password: pass.value }, t("Password set"));
      if (out.ok) closeModal();
      else go.disabled = false;
    };
    bar.append(el("span", "grow"), cancel, go);
    ed.append(bar);
    openModal(ed);
    $("#modal").classList.add("lib");
    pass.focus({ preventScroll: true });
  }

  function showAudit(a) {
    api("server-link/admin/audit?id=" + encodeURIComponent(a.id)).then((out) => {
      const ed = el("div", "list sv-sheet sv-audit");
      ed.append(el("b", "sv-sheet-title", t("What was done about {name}", { name: a.username })));
      const list = out.events || [];
      if (!list.length) ed.append(el("div", "empty-state", t("Nothing has been done about this account.")));
      for (const ev of list) {
        ed.append(el("div", "sv-audit-row", [
          ev.created_at ? new Date(ev.created_at).toLocaleString() : "",
          ev.action, ev.actor, ev.target, ev.detail,
        ].filter(Boolean).join(" · ")));
      }
      const bar = el("div", "bar");
      const close = el("button", "text", t("Close"));
      close.type = "button";
      close.onclick = () => closeModal();
      bar.append(el("span", "grow"), close);
      ed.append(bar);
      openModal(ed);
      $("#modal").classList.add("lib");
      close.focus({ preventScroll: true });
    }).catch((e) => status(t("Couldn't read the audit log: {error}", { error: e?.message || String(e) }), "err"));
  }

  function showAdminProjects(a) {
    api("server-link/admin/projects?id=" + encodeURIComponent(a.id)).then((out) => {
      const ed = el("div", "list sv-sheet");
      ed.append(el("b", "sv-sheet-title", t("{name}'s projects", { name: a.username })));
      const list = out.projects || [];
      if (!list.length) ed.append(el("div", "empty-state", t("No projects.")));
      for (const p of list) {
        ed.append(el("div", "sv-audit-row", [p.name || baseName(p.key) || p.key, t(p.sessions === 1 ? "{n} conversation" : "{n} conversations", { n: p.sessions || 0 }), p.device].filter(Boolean).join(" · ")));
      }
      const bar = el("div", "bar");
      const close = el("button", "text", t("Close"));
      close.type = "button";
      close.onclick = () => closeModal();
      bar.append(el("span", "grow"), close);
      ed.append(bar);
      openModal(ed);
      $("#modal").classList.add("lib");
      close.focus({ preventScroll: true });
    }).catch((e) => status(t("Couldn't read them: {error}", { error: e?.message || String(e) }), "err"));
  }

  function adminRows() {
    if (adminErr) return empty(t("The accounts couldn't be read."), adminErr);
    if (!admin) return skeleton();
    const me = data?.account?.username;
    const box = el("div", "list sv-admin");
    const top = el("div", "sv-admin-top");
    const add = el("button", "text primary", t("Make an account"));
    add.type = "button";
    add.onclick = () => askCreateAccount();
    top.append(el("span", "sv-admin-note", t("Every account of this server.")), el("span", "grow"), add);
    box.append(top);
    for (const a of admin.accounts || []) {
      const row = el("div", "row sv-acct" + (a.disabled ? " off" : ""));
      const who = el("div", "who");
      const flags = [a.admin ? t("Administrator") : "", a.disabled ? t("Disabled") : "", a.username === me ? t("You") : ""].filter(Boolean);
      who.append(
        el("div", "name", a.display_name || a.username),
        el("div", "sub", [a.username, ...flags].join(" · ")),
      );
      row.append(who);
      const audit = el("button", "text sv-sess-act", t("Log"));
      audit.type = "button";
      audit.onclick = (e) => { e.stopPropagation(); showAudit(a); };
      const projectsBtn = el("button", "text sv-sess-act", t("Projects"));
      projectsBtn.type = "button";
      projectsBtn.onclick = (e) => { e.stopPropagation(); showAdminProjects(a); };
      const pass = el("button", "text sv-sess-act", t("Password"));
      pass.type = "button";
      pass.onclick = (e) => { e.stopPropagation(); askResetPassword(a); };
      const dis = el("button", "text sv-sess-act", a.disabled ? t("Enable") : t("Disable"));
      dis.type = "button";
      dis.onclick = (e) => {
        e.stopPropagation();
        adminDo("server-link/admin/disabled", { id: a.id, disabled: !a.disabled },
          a.disabled ? t("Enabled {name}", { name: a.username }) : t("Disabled {name}", { name: a.username }));
      };
      const adm = el("button", "text sv-sess-act", a.admin ? t("Remove admin") : t("Make admin"));
      adm.type = "button";
      adm.onclick = (e) => {
        e.stopPropagation();
        adminDo("server-link/admin/admin", { id: a.id, admin: !a.admin },
          a.admin ? t("{name} is no longer an administrator", { name: a.username }) : t("{name} is an administrator", { name: a.username }));
      };
      row.append(audit, projectsBtn, pass, dis, adm);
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
    else if (tab === "admin") wrap.append(adminRows());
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
