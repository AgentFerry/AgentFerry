// Projects: the folders the agents on this computer worked in — the scan's
// projects, every agent's together, newest first — with the agents that ran
// in each and its newest sessions. It is the window's first page: what
// agentferry is about is the work the agents did here, and where it lives,
// not the models behind them. A session opens the Sessions page on it; a
// project's newest conversation can be carried on to another agent here, as
// a session's row carries one. Everything comes from /api/projects.
//
// A page the Projects plugin adds to the window (kernel.js), its words in
// i18n.js beside this file. Classic script, loaded before app.js: what runs
// as it loads touches neither the page nor app.js. mount, at agentferry.start,
// is handed the page; open loads it, and relang draws it again in a new
// language.
agentferry.plugin("projects", (ctx) => {
  let page = null;
  let data = null;      // /api/projects
  let scan = null;
  let scanning = false;
  let prog = null;
  let progTimer = 0;
  let timelineOn = false;
  let timeline = [];      // /api/sessions/health, the scan status on this page
  let failed = "";
  let query = "";
  let shownFor = "";    // the query shown was drawn for
  let agent = "";       // the agent whose projects are listed ("" for every agent's)
  let open = new Set(); // the projects unfolded, by cwd
  let drawn = 0;        // the projects of the list drawn so far
  const SM_PAGE = 50;
  let busy = false;
  // a load that finished while another tab was open still has to draw
  // when Projects is shown again; dropping it left the page blank
  let pending = false;
  // the agents picked in the consent (the Sessions page's, asked here too
  // because this is the window's first page), and whether it is being saved
  const picked = new Set();
  let picking = false;

  // baseName is a folder's own name, as its project row shows it.
  const baseName = (p) => p.replace(/[\\/]+$/, "").split(/[\\/]/).pop() || p;

  // whereOf is where a project is: the folder it is in, with the home
  // folder as ~ (the whole path is the row's title).
  const whereOf = (p) => {
    const home = data?.home || "";
    const up = p.replace(/[\\/]+$/, "");
    const cut = Math.max(up.lastIndexOf("/"), up.lastIndexOf("\\"));
    if (home && up === home) return "~";
    const parent = cut < 0 ? "" : cut === 0 ? "/" : up.slice(0, cut);
    if (!home || !parent) return parent;
    return parent === home ? "~" : parent.startsWith(home + "/") || parent.startsWith(home + "\\") ? "~" + parent.slice(home.length) : parent;
  };

  const asList = (v) => Array.isArray(v) ? v : [];
  const matches = (p, words) => {
    const hay = [p.cwd, p.name, p.remote, baseName(p.cwd || ""), p.latest?.title, ...asList(p.agents).map((a) => a.name), ...asList(p.recent).map((s) => s.title)]
      .join(" ").toLowerCase();
    return words.every((w) => hay.includes(w));
  };
  // shown is the list drawn: the picked agent's projects (every agent's when
  // none is picked), narrowed by the search words
  const shown = () => {
    const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
    let all = data?.projects || [];
    if (agent) all = all.filter((p) => asList(p.agents).some((a) => a.agent === agent));
    return words.length ? all.filter((p) => matches(p, words)) : all;
  };
  // agentOf is a project's row of the picked agent (null when every agent's
  // sessions are listed): its count, newest session and newest few
  const agentOf = (p) => agent ? asList(p.agents).find((a) => a.agent === agent) || null : null;
  // scopeAgents is every agent that worked here, with the projects and
  // sessions it has among them, the most sessions first: the page's chips
  function scopeAgents() {
    const by = new Map();
    for (const p of data?.projects || []) {
      for (const a of asList(p.agents)) {
        let x = by.get(a.agent);
        if (!x) { x = { agent: a.agent, name: a.name, icon: a.icon, projects: 0, sessions: 0 }; by.set(a.agent, x); }
        x.projects++;
        x.sessions += a.count;
      }
    }
    return [...by.values()].sort((a, b) => b.sessions - a.sessions || a.name.localeCompare(b.name));
  }

  function safeDraw() {
    try { draw(); }
    catch (e) {
      failed = e?.message || String(e);
      if (!page) return;
      page.replaceChildren(el("div", "empty-state", failed));
    }
  }

  async function load() {
    if (busy) { pending = true; return; }
    busy = true;
    scanning = true;
    prog = null;
    if (view === "projects") safeDraw();
    const poll = async () => {
      if (!scanning) return;
      try { prog = await api("sessions/progress"); } catch { /* the message stays */ }
      if (scanning && view === "projects") paintScan();
      if (scanning) progTimer = setTimeout(poll, 500);
    };
    poll();
    try {
      data = await api("projects");
      scan = await api("sessions/health").catch(() => null);
      failed = "";
      drawn = 0;
      // an agent the consent no longer lets this page read leaves the list
      // to every agent's
      if (agent && !(data.projects || []).some((p) => asList(p.agents).some((a) => a.agent === agent))) agent = "";
    } catch (e) {
      failed = e?.message || String(e);
    } finally {
      scanning = false;
      clearTimeout(progTimer);
      busy = false;
      if (view === "projects") safeDraw();
      else pending = true;
      if (pending && view === "projects") { pending = false; safeDraw(); }
    }
  }

  // consentApplies: a fresh install reads no agent's sessions until the
  // reader says which, and this page, the window's first, asks as the
  // Sessions page does (gateway mode reads none here whatever the choice).
  const consentApplies = () => data?.reads && data.reads.asked === false && !data.reads.gateway;

  function consentCard() {
    const found = data.reads.found || [];
    const card = el("div", "list sm-consent");
    const title = el("b", "sm-consent-title", t("Show your agents' sessions?"));
    title.id = "pjConsentTitle";
    card.setAttribute("role", "group");
    card.setAttribute("aria-labelledby", title.id);
    const words = el("div", "sm-consent-words");
    words.append(title, el("p", "sm-consent-sub", t("agentferry reads no agent's session history until you allow it. Pick the agents whose sessions this page may show; what agentferry's gateway served is counted either way. You can change this in Settings › Privacy.")));
    card.append(words);
    if (found.length) {
      const list = el("div", "sm-consent-list");
      for (const x of found) {
        const on = picked.has(x.agent);
        const row = el("div", "sm-consent-row");
        const name = el("span", "sm-consent-name", x.name);
        name.id = "pjConsent-" + x.agent;
        const sw = el("button", "lib-switch" + (on ? " on" : ""));
        sw.type = "button";
        sw.setAttribute("role", "switch");
        sw.setAttribute("aria-checked", String(on));
        sw.setAttribute("aria-labelledby", name.id);
        sw.disabled = picking;
        sw.append(el("i"));
        sw.onclick = (e) => {
          e.stopPropagation();
          if (picked.has(x.agent)) picked.delete(x.agent); else picked.add(x.agent);
          const now = picked.has(x.agent);
          sw.classList.toggle("on", now);
          sw.setAttribute("aria-checked", String(now));
          const some = card.querySelector(".sm-consent-some");
          if (some) some.disabled = picking || !picked.size;
        };
        row.onclick = () => sw.click();
        row.append(icon(x.icon), name, sw);
        list.append(row);
      }
      words.append(list);
    } else {
      words.append(el("p", "sm-consent-none", t("No agent's sessions were found on this computer yet.")));
    }
    const acts = el("div", "sm-consent-acts");
    const save = async (all) => {
      picking = true;
      draw();
      const agents = {};
      for (const x of found) agents[x.agent] = all || picked.has(x.agent);
      try {
        await api("sessions/reads", { all, agents });
        picked.clear();
        await load();
      } catch (err) { status(err.message, "err"); }
      finally { picking = false; draw(); }
    };
    if (found.length) {
      const some = el("button", "text sm-consent-some", t("Allow selected"));
      some.type = "button";
      some.disabled = picking || !picked.size;
      some.onclick = () => save(false);
      acts.append(some);
    }
    const all = el("button", "text primary sm-consent-all", t("Allow all"));
    all.type = "button";
    all.disabled = picking;
    all.onclick = () => save(true);
    acts.append(all);
    card.append(acts);
    return card;
  }

  function projectSummary(list) {
    let sessions = 0;
    const agents = new Set();
    let projects = 0;
    let loose = 0;
    for (const p of list) {
      sessions += p.sessions || 0;
      for (const a of p.agents || []) agents.add(a.agent);
      if (p.unattributed) loose += p.sessions || 0;
      else projects++;
    }
    let text = t("{projects} projects · {sessions} sessions · {agents} agents", { projects, sessions, agents: agents.size });
    if (loose) text += " · " + t("{n} not attributed", { n: loose });
    return text;
  }

  function head() {
    const h = el("div", "usage-head sm-head");
    const sum = el("span", "pj-sum");
    const list = shown();
    // nothing is read yet to count, and nothing to search
    if (!consentApplies()) sum.textContent = projectSummary(list);
    const q = el("input", "sess-filter sm-filter");
    q.type = "search";
    q.spellcheck = false;
    q.autocomplete = "off";
    q.placeholder = t("Search projects");
    q.setAttribute("aria-label", t("Search projects"));
    q.hidden = !!consentApplies();
    q.value = query;
    // the list is drawn again, not the field: typing keeps the caret
    q.oninput = () => { query = q.value; drawn = Math.min(SM_PAGE, shown().length); redraw(); };
    q.onkeydown = (e) => {
      if (e.key === "Escape" && q.value) { e.stopPropagation(); q.value = ""; query = ""; drawn = Math.min(SM_PAGE, shown().length); redraw(); }
    };
    h.append(sum, q);
    return h;
  }

  // scopeBar picks an agent, whose projects the list then shows — each
  // agent's sessions grouped by the project they ran in, as the Sessions
  // page does, with every agent's together one chip away. A chip counts the
  // agent's projects and, on hover, its sessions.
  function scopeBar() {
    const box = el("div", "pj-scope");
    box.setAttribute("role", "group");
    box.setAttribute("aria-label", t("Show one agent's projects"));
    const all = el("button", "pj-tab" + (!agent && !timelineOn ? " on" : ""));
    all.type = "button";
    all.setAttribute("aria-pressed", String(!agent && !timelineOn));
    all.append(el("span", "", t("All agents")));
    all.onclick = () => pickAgent("");
    box.append(all);
    const tl = el("button", "pj-tab" + (timelineOn ? " on" : ""));
    tl.type = "button";
    tl.setAttribute("aria-pressed", String(timelineOn));
    tl.append(el("span", "", t("Timeline")));
    tl.onclick = async () => {
      timelineOn = true;
      agent = "";
      try { timeline = await api("sessions/timeline"); }
      catch (e) { timeline = []; status(e.message, "err"); }
      if (!Array.isArray(timeline)) timeline = [];
      draw();
    };
    box.append(tl);
    for (const a of scopeAgents()) {
      const b = el("button", "pj-tab" + (agent === a.agent ? " on" : ""));
      b.type = "button";
      b.setAttribute("aria-pressed", String(agent === a.agent));
      b.title = t(a.sessions === 1 ? "{n} session" : "{n} sessions", { n: a.sessions });
      b.append(icon(a.icon), el("span", "", a.name), el("em", "", String(a.projects)));
      b.onclick = () => pickAgent(a.agent);
      box.append(b);
    }
    return box;
  }

  function pickAgent(id) {
    timelineOn = false;
    if (agent === id) { draw(); return; }
    agent = id;
    drawn = 0;
    const old = page.querySelector(".pj-scope");
    if (old) old.replaceWith(scopeBar());
    redraw();
  }

  // carryPick is a project's newest conversation carried on to another
  // agent, as a session's own row offers it: a new session of that agent's
  // is made from it and listed, or its own line copies.
  function carryPick(p, s) {
    const b = el("button", "sess-pick sess-carry pj-carry");
    b.type = "button";
    b.setAttribute("aria-haspopup", "menu");
    b.setAttribute("aria-expanded", "false");
    b.title = t("Continues the newest conversation in another agent");
    b.append(el("span", "", t("Continue newest conversation")), svg(CHEV, 11, 1.6));
    b.onclick = (e) => {
      e.stopPropagation();
      const opts = s.carry.map((c) => ({
        v: c.agent, name: agentName(p, c.agent), note: c.convert ? t("Make a {agent} session from it", { agent: agentName(p, c.agent) }) : t("Copy the command"),
        title: c.convert ? t("A new {agent} session is made from this conversation", { agent: agentName(p, c.agent) }) : c.command,
      }));
      openProtoMenu(b, opts, "", (to) => {
        b.focus({ preventScroll: true });
        const c = s.carry.find((x) => x.agent === to);
        if (!c) return;
        if (c.convert) {
          api("sessions/carry", { agent: s.agent, id: s.id, to, open: false }).then((r) => {
            status(t("This conversation was written into {agent}'s history", { agent: agentName(p, to) }), "ok");
            if (r.restart) {
              const ed = el("div", "editor pj-ferry-done");
              const head = el("div", "ehead");
              head.append(el("b", "", t("Continue the newest conversation in another agent")));
              const body = el("div", "ebody pj-switch-body");
              body.append(el("p", "lib-confirm", t("This conversation was written into {agent}'s history", { agent: agentName(p, to) })), restartNote({ to, toName: agentName(p, to) }));
              const bar = el("div", "bar");
              const done = el("button", "primary", t("Done"));
              done.type = "button";
              done.onclick = () => closeModal();
              bar.append(el("span", "grow"), done);
              ed.append(head, body, bar);
              openModal(ed);
              done.focus({ preventScroll: true });
              return;
            }
            reveal({ agent: r.agent, id: r.id }, p.cwd);
          }, (err) => status(err.message, "err"));
        } else {
          copy(c.command, t("Command"));
          status(t("This did not enter {agent}'s own history. Run the copied command there to continue.", { agent: agentName(p, to) }), "ok");
          reveal(s, p.cwd);
        }
      }, "Continue the newest conversation in another agent", "sess-carry-menu", "right");
      document.querySelectorAll(".proto-menu .pm-item").forEach((b2, i) => b2.firstChild.after(icon(lookOf(opts[i]?.v).icon)));
    };
    return b;
  }

  // agentName and lookOf are an agent's name and icon as its row shows
  // them: its own sessions here name it, or the server's looks do (a carry
  // target that worked in no folder of this computer's yet).
  const lookOf = (id) => data?.looks?.[id] || { name: id, icon: "generic" };
  const agentName = (p, id) => asList(p.agents).find((a) => a.agent === id)?.name || lookOf(id).name;

  // switchPick gives the project to another agent: the same folder, with
  // the source agent's instructions, skills, subagents and MCP servers
  // written into the files the target agent reads there. The menu offers
  // every agent found on this computer that can take a project; what the
  // target already has is named in the preview and kept.
  function switchPick(p) {
    if (p.unattributed || !p.cwd) return null;
    const from = p.latest?.agent || "";
    const targets = (data?.targets || []).filter((a) => a.agent && a.agent !== from);
    if (!targets.length) return null;
    const b = el("button", "sess-pick pj-switch");
    b.type = "button";
    b.setAttribute("aria-haspopup", "menu");
    b.setAttribute("aria-expanded", "false");
    b.title = t("Gives the project setup to another agent");
    b.append(el("span", "", t("Fork project setup")), svg(CHEV, 11, 1.6));
    b.onclick = (e) => {
      e.stopPropagation();
      const opts = targets.map((a) => ({
        v: a.agent, name: a.name,
        note: t("Same folder, its own setup"),
        title: t("Give this project to {agent}", { agent: a.name }),
      }));
      openProtoMenu(b, opts, "", (to) => {
        b.focus({ preventScroll: true });
        previewSwitch(p, to);
      }, "Gives the project setup to another agent", "pj-switch-menu", "right");
      document.querySelectorAll(".proto-menu .pm-item").forEach((b2, i) => b2.firstChild.after(icon(targets[i]?.icon)));
    };
    return b;
  }

  // ferryPick is the project-level ferry: the target agent's own project
  // list must show the folder, and every conversation in the project is
  // copied. A fork stays the other button.
  function ferryPick(p) {
    if (p.unattributed || !p.cwd) return null;
    const from = p.latest?.agent || "";
    const targets = (data?.targets || []).filter((a) => (a.project || a.talk) && a.agent && a.agent !== from);
    if (!targets.length) return null;
    const b = el("button", "sess-pick pj-ferry");
    b.type = "button";
    b.setAttribute("aria-haspopup", "menu");
    b.setAttribute("aria-expanded", "false");
    b.title = t("Ferry this project, including its conversations");
    b.append(el("span", "", t("Ferry project")), svg(CHEV, 11, 1.6));
    b.onclick = (e) => {
      e.stopPropagation();
      const opts = targets.map((a) => ({
        v: a.agent, name: a.name,
        note: a.list ? t("Its own project list, with the conversations") : a.project ? t("This agent opens this folder as the project.") : t("Conversations only. This agent has no project list to read back."),
        title: t("Ferry this project to {agent}", { agent: a.name }),
      }));
      openProtoMenu(b, opts, "", (to) => {
        b.focus({ preventScroll: true });
        previewFerry(p, to);
      }, "Ferry this project, including its conversations", "pj-ferry-menu", "right");
      document.querySelectorAll(".proto-menu .pm-item").forEach((b2, i) => b2.firstChild.after(icon(targets[i]?.icon)));
    };
    return b;
  }

  async function previewFerry(p, to) {
    const from = p.latest?.agent || "";
    const target = (data?.targets || []).find((a) => a.agent === to) || {};
    const flags = "&project=1" + (target.talk ? "&full=1" : "");
    let plan;
    try {
      plan = await api("projects/switch?cwd=" + encodeURIComponent(p.cwd) + "&from=" + encodeURIComponent(from) + "&to=" + encodeURIComponent(to) + flags);
    } catch (e) { status(e.message, "err"); return; }
    askFerry(p, plan);
  }

  // sizeText and spanText describe what a project ferry would carry, in
  // the preview and the result (F-275).
  function sizeText(bytes) {
    const b = Number(bytes) || 0;
    if (b >= 1048576) return (b / 1048576).toFixed(1) + " MB";
    if (b >= 1024) return Math.round(b / 1024) + " KB";
    return b + " B";
  }
  function spanText(first, last) {
    const day = (v) => (v ? String(v).slice(0, 10) : "");
    const a = day(first), b = day(last);
    if (!a && !b) return "";
    if (!a || a === b) return a || b;
    return a + " → " + b;
  }
  // statsLine is the count, size and time span of the project's
  // conversations (F-275), and how many the target can import (F-276).
  function statsLine(stats, toName) {
    if (!stats || !stats.sessions) return null;
    const box = el("div", "pj-stats");
    const span = spanText(stats.first, stats.last);
    box.append(el("p", "", t("{n} conversations · {size} · {span}", { n: stats.sessions, size: sizeText(stats.bytes), span: span || "—" })));
    if (typeof stats.importable === "number") {
      box.append(el("p", "hint", t("{n} of {total} can be imported into {agent}", { n: stats.importable, total: stats.sessions, agent: toName })));
    }
    return box;
  }

  function askFerry(p, plan) {
    const ed = el("div", "editor pj-ferry-ask");
    const head = el("div", "ehead");
    head.append(el("b", "", t("Ferry this project to {agent}", { agent: plan.toName })));
    const body = el("div", "ebody pj-switch-body");
    const target = (data?.targets || []).find((a) => a.agent === plan.to) || {};
    const listed = !!target.project;
    const talk = !!target.talk;
    const lead = listed && talk
      ? t("Every conversation in this project is copied into {agent}. The source folder is not removed.", { agent: plan.toName })
      : listed
        ? t("{agent} opens this folder as the project. Its conversations stay where they are: this agent has no session store agentferry can write. The source folder is not removed.", { agent: plan.toName })
        : t("Conversations are copied into {agent}. It has no project list agentferry can read back, so this is not a project it lists. The source folder is not removed.", { agent: plan.toName });
    body.append(el("p", "lib-confirm", lead));
    const st = statsLine(plan.stats, plan.toName);
    if (st) body.append(st);
    // What cannot be carried stays visible before anything is written.
    const blocked = (plan.items || []).filter((it) => it.action === "unsupported");
    if (blocked.length) {
      const list = el("div", "list pj-switch-items");
      for (const it of blocked) {
        const r = el("div", "row pj-switch-item");
        r.dataset.action = it.action;
        const who = el("div", "who");
        who.append(el("div", "name", it.name || it.target || it.source || t("Not carried over")));
        who.append(el("div", "sub", it.note ? t(it.note) : ""));
        r.append(who, el("span", "pj-switch-tag", t("Not carried over")));
        list.append(r);
      }
      body.append(list);
    }
    const mode = el("select", "pj-switch-mode");
    for (const [v, name] of [["share", "Same folder"], ["copy", "Copy the folder"], ["unbound", "A folder of its own"]]) {
      const o = el("option");
      o.value = v;
      o.textContent = t(name);
      mode.append(o);
    }
    mode.title = t("Where the other agent's files go. The source folder stays.");
    const markHint = el("p", "hint");
    const paintMark = () => {
      const hidden = mode.value !== "share" || target.mark || !listed;
      markHint.hidden = hidden;
      markHint.textContent = hidden ? "" : t("{agent} does not show a project note, and this folder keeps its name, so it will not say the project came from {from}.", { agent: plan.toName, from: plan.fromName });
    };
    mode.addEventListener("change", paintMark);
    paintMark();
    body.append(markHint, mode);
    const inc = el("input");
    inc.type = "checkbox";
    const incLab = el("label", "pj-switch-carry");
    incLab.append(inc, el("span", "who", t("Only what changed")));
    incLab.title = t("Skip the write when this project's sessions match the last ferry.");
    body.append(incLab);
    const both = el("input");
    both.type = "checkbox";
    const bothLab = el("label", "pj-switch-carry");
    bothLab.append(both, el("span", "who", t("Sync both ways")));
    bothLab.title = t("Either side may be the source. If both changed, nothing is written.");
    body.append(bothLab);
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "primary", t("Ferry to {agent}", { agent: plan.toName }));
    go.type = "button";
    const send = (retry) => api("projects/switch", { cwd: p.cwd, from: plan.from, to: plan.to, project: listed, full: talk, mode: mode.value, incremental: inc.checked, bidirectional: both.checked, retry });
    const finish = async (r) => {
      const dir = r.dir || p.cwd;
      open.add(dir);
      agent = plan.to;
      await load();
      ferryDone(plan, r, dir, p);
    };
    go.onclick = async () => {
      go.disabled = true;
      go.classList.add("busy");
      go.textContent = t("Ferrying…");
      try {
        const r = await send("");
        const undone = (r.steps || []).filter((s) => !s.done && (listed || (s.name !== "list" && s.name !== "readback")));
        if (undone.length) {
          const again = el("div", "list");
          for (const s of undone) {
            const b = el("button", "text", t("Retry {step}", { step: t(stepName(s.name)) }));
            b.type = "button";
            b.onclick = async () => {
              b.disabled = true;
              try {
                const next = await send(s.name);
                if ((next.steps || []).every((x) => x.done || x.name !== s.name)) b.remove();
                if (!again.childElementCount) finish(next);
              } catch (err) { b.disabled = false; status(err.message, "err"); }
            };
            again.append(b);
          }
          body.replaceChildren(again);
          return;
        }
        await finish(r);
      } catch (e) {
        go.disabled = false;
        go.classList.remove("busy");
        go.textContent = t("Ferry to {agent}", { agent: plan.toName });
        status(e.message, "err");
      }
    };
    bar.append(el("span", "grow"), cancel, go);
    ed.append(head, body, bar);
    openModal(ed);
    go.focus({ preventScroll: true });
  }

  // restartNote: a ferry to an agent whose app reads its lists only as it
  // starts (Claude Desktop) is complete on disk, but the app shows it after
  // a restart. The button is the Agents row's own Restart, for this agent.
  function restartNote(plan) {
    const p = el("p", "hint pj-restart-hint");
    p.append(el("span", "", t("{agent} reads its project and conversation lists only when it starts. Quit and open it again to see this ferry there.", { agent: plan.toName })));
    const go = el("button", "text", t("Restart {agent}", { agent: plan.toName }));
    go.type = "button";
    go.onclick = async () => {
      if (!(await confirmRestart(plan.toName))) return;
      go.disabled = true;
      go.classList.add("busy");
      try {
        // the ferry wrote conversations, not settings, so the app isn't
        // "behind" by agentferry's own test: restart it because it's asked
        await api("agents/restart/" + plan.to, { force: true });
        status(t("{agent} restarted", { agent: plan.toName }), "ok");
      } catch (e) {
        go.disabled = false;
        go.classList.remove("busy");
        status(e.message, "err");
      }
    };
    p.append(go);
    return p;
  }

  function ferryDone(plan, r, dir, p) {
    const ed = el("div", "editor pj-ferry-done");
    const head = el("div", "ehead");
    head.append(el("b", "", t("{agent} · Project", { agent: plan.toName })));
    const body = el("div", "ebody pj-switch-body");
    const projName = (p && p.name) || String(dir || "").split(/[\\/]/).filter(Boolean).pop() || dir;
    body.append(el("p", "lib-confirm", projName));
    body.append(el("p", "hint", t("Path: {path}", { path: dir }) + (p && p.remote ? " · " + p.remote : "")));
    const when = r.fork && r.fork.at ? shownWhen({ last: r.fork.at }) : "";
    body.append(el("p", "hint", t("Source: {agent}", { agent: plan.fromName }) + (when ? " · " + when : "")));
    const st = statsLine(r.stats || plan.stats, plan.toName);
    if (st) body.append(st);
    const tally = r.tally || {};
    if (tally.source || tally.written || tally.skipped || tally.failed) body.append(el("p", "", t("{source} source, {written} written, {skipped} skipped, {failed} failed", r.tally)));
    // The source count checked back from the target's own store (F-281).
    const rec = r.reconcile;
    if (rec) {
      body.append(el("p", rec.ok ? "hint" : "", t("{source} source conversations · {target} listed in {agent}", { source: rec.source, target: rec.target, agent: plan.toName })));
      if (rec.missing && rec.missing.length) body.append(el("p", "hint", t("Could not confirm: {ids}", { ids: rec.missing.join(", ") })));
      if (rec.note) body.append(el("p", "hint", rec.note));
    }
    if (r.official && r.official.how === "folder") body.append(el("p", "hint", t("This agent opens this folder as the project.")));
    else if (r.official) body.append(el("p", "hint", t("The target agent lists this folder.")));
    else body.append(el("p", "hint", t("Copied as conversations. {agent} does not list this as a project.", { agent: plan.toName })));
    // What the target's own lists said, read independently of the files
    // this ferry wrote. A partial or missing answer is not a success.
    const native = r.native || (r.official && r.official.native) || "";
    if (native === "confirmed") body.append(el("p", "hint", t("Native visibility confirmed in the target agent.")));
    else if (native === "partial") body.append(el("p", "hint", t("Native visibility partly confirmed in the target agent.")));
    else if (native === "none") body.append(el("p", "hint", t("Native visibility not confirmed in the target agent.")));
    const steps = r.steps || [];
    if (steps.length) {
      const doneSteps = steps.filter((s) => s.done).length;
      body.append(el("p", "hint", t("{done} of 6 steps", { done: doneSteps })));
      for (const s of steps.filter((x) => !x.done)) {
        body.append(el("p", "hint", t("{name} not done", { name: t(stepName(s.name)) }) + (s.note ? " · " + t(s.note) : "")));
      }
    }
    // The conversations this ferry wrote, each openable on this page.
    const carried = r.sessions && r.sessions.length ? r.sessions : (r.session ? [r.session] : []);
    if (carried.length) {
      const list = el("div", "list pj-switch-items");
      for (const c of carried.slice(0, 8)) {
        const row = el("div", "row pj-switch-item");
        const who = el("div", "who");
        who.append(el("div", "name", c.source || c.id));
        who.append(el("div", "sub", [c.sourceAgent || c.agent, c.agent, c.batchId ? "#" + c.batchId : "", c.path].filter(Boolean).join(" · ")));
        const show = el("button", "text sess-view", t("Show conversation"));
        show.type = "button";
        show.onclick = (e) => {
          e.stopPropagation();
          closeModal();
          reveal({ agent: c.agent, id: c.id }, dir);
        };
        row.append(who, show);
        list.append(row);
      }
      body.append(list);
    }
    const reasons = r.tally && r.tally.reasons || [];
    if (reasons.length) {
      body.append(el("p", "hint", tally.failed ? t("Partial result") : t("Details")));
      const list = el("div", "list");
      for (const reason of reasons) list.append(el("div", "row", el("div", "who", el("div", "name", t(reason)))));
      body.append(list);
    }
    if (r.restart) body.append(restartNote(plan));
    // Next steps on the target's project: open it there, read the carried
    // conversations here, or ferry the project on to another agent (F-271).
    const bar = el("div", "bar");
    const openB = el("button", "text", t("Open {agent}", { agent: plan.toName }));
    openB.type = "button";
    openB.onclick = async () => {
      try { await api("agents/open", { Agent: plan.to }); } catch (e) { status(e.message, "err"); }
    };
    const viewB = el("button", "text", t("View carried conversations"));
    viewB.type = "button";
    viewB.disabled = !carried.length;
    viewB.onclick = () => {
      if (!carried.length) return;
      const c = carried[0];
      closeModal();
      reveal({ agent: c.agent, id: c.id }, dir);
    };
    const nextB = el("button", "text", t("Ferry on to another agent"));
    nextB.type = "button";
    nextB.onclick = () => pickNextFerry(p, plan, dir);
    const done = el("button", "primary", t("Done"));
    done.type = "button";
    done.onclick = () => closeModal();
    bar.append(openB, viewB, nextB, el("span", "grow"), done);
    ed.append(head, body, bar);
    openModal(ed);
    done.focus({ preventScroll: true });
  }

  // pickNextFerry offers the other agents a completed ferry's project can
  // go on to, from the source agent, so one project can reach several.
  function pickNextFerry(p, plan, dir) {
    const targets = (data?.targets || []).filter((a) => a.agent && a.agent !== plan.to && a.agent !== plan.from && (a.project || a.talk));
    const ed = el("div", "editor pj-ferry-next");
    const head = el("div", "ehead");
    head.append(el("b", "", t("Ferry this project to another agent")));
    const body = el("div", "ebody pj-switch-body");
    if (!targets.length) body.append(el("p", "hint", t("No other agent can take this project.")));
    const list = el("div", "list pj-switch-items");
    for (const a of targets) {
      const row = el("button", "row pj-switch-item");
      row.type = "button";
      const who = el("div", "who");
      who.append(el("div", "name", a.name));
      who.append(el("div", "sub", a.project ? t("This agent opens this folder as the project.") : t("Conversations only. This agent has no project list to read back.")));
      row.append(icon(a.icon), who);
      row.onclick = () => {
        closeModal();
        const src = Object.assign({}, p, { cwd: dir, latest: Object.assign({}, p?.latest || {}, { agent: plan.from }) });
        previewFerry(src, a.agent);
      };
      list.append(row);
    }
    if (targets.length) body.append(list);
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    bar.append(el("span", "grow"), cancel);
    ed.append(head, body, bar);
    openModal(ed);
    cancel.focus({ preventScroll: true });
  }

  // previewSwitch asks what the switch would do, then shows it before
  // anything is written.
  async function previewSwitch(p, to) {
    const from = p.latest?.agent || "";
    let plan;
    try {
      plan = await api("projects/switch?cwd=" + encodeURIComponent(p.cwd) + "&from=" + encodeURIComponent(from) + "&to=" + encodeURIComponent(to));
    } catch (e) { status(e.message, "err"); return; }
    askSwitch(p, plan);
  }

  const KIND = {
    instructions: "Instructions",
    skills: "Skills",
    mcp: "MCP servers",
    subagents: "Subagents",
    hooks: "Hooks",
    settings: "Model & provider settings",
    ignore: "Ignore rules",
    session: "Conversation",
  };
  const ACTION = {
    add: "Add",
    change: "Append",
    skip: "Already there",
    unsupported: "Not carried over",
  };

  // askSwitch is the switch's preview: every thing it would carry, with
  // what it can't, and the newest conversation offered beside it.
  function stepName(name) {
    return { preview: "Preview", write: "Write", list: "Project list", sessions: "Sessions", stamp: "Mark", readback: "Read back" }[name] || name;
  }

  function askSwitch(p, plan) {
    const ed = el("div", "editor pj-switch-ask");
    const head = el("div", "ehead");
    head.append(el("b", "", t("Give this project to {agent}", { agent: plan.toName })));
    const body = el("div", "ebody pj-switch-body");
    // the conversation a switch could carry is the checkbox below; what it
    // can't carry stays in the list, with how many are left behind
    const rows = plan.items.filter((it) => !(it.kind === "session" && it.action === "add"));
    const seeded = rows.some((it) => it.kind === "instructions" && !it.source && it.action === "add");
    body.append(el("p", "lib-confirm", t("The folder stays where it is, so both agents work in the same checkout. Nothing of {from}'s is overwritten; the setup goes into the files {to} reads, and anything already there is kept.", { from: plan.fromName, to: plan.toName })));
    if (seeded) body.append(el("p", "hint", t("This project has no instructions file yet, so a short memory seed is made for it first.")));
    if (rows.length) {
      const list = el("div", "list pj-switch-items");
      for (const it of rows) {
        const row = el("div", "row pj-switch-item");
        row.dataset.action = it.action;
        const who = el("div", "who");
        const name = it.name || it.target || it.source || "";
        who.append(el("div", "name", name));
        const sub = [KIND[it.kind] ? t(KIND[it.kind]) : it.kind, it.target && it.target !== name ? it.target : "", it.note ? t(it.note) : ""].filter(Boolean).join(" · ");
        who.append(el("div", "sub", sub));
        const tag = el("span", "pj-switch-tag", t(ACTION[it.action] || it.action));
        row.append(who, tag);
        list.append(row);
      }
      body.append(list);
    } else if (!plan.relay) {
      body.append(el("p", "hint", t("This agent already has everything the other one has here.")));
    }
    let carryBox = null;
    const mode = el("select", "pj-switch-mode");
    for (const [v, name] of [["share", "Same folder"], ["copy", "Copy the folder"], ["unbound", "A folder of its own"]]) {
      const o = el("option");
      o.value = v;
      o.textContent = t(name);
      mode.append(o);
    }
    mode.title = t("Where the other agent's files go. The source folder stays.");
    body.append(mode);
    const fullLab = el("label", "pj-switch-carry");
    const fullBox = el("input");
    fullBox.type = "checkbox";
    const fullWords = el("span", "who");
    fullWords.append(el("span", "name", t("Import every conversation")), el("span", "sub", t("Copies each of this project's conversations into the target. Leave this off for a handoff only.")));
    fullLab.append(fullBox, fullWords);
    body.append(fullLab);
    const inc = el("input");
    inc.type = "checkbox";
    const incLab = el("label", "pj-switch-carry");
    incLab.append(inc, el("span", "who", t("Only what changed")));
    incLab.title = t("Skip the write when this project's sessions match the last ferry.");
    body.append(incLab);
    const both = el("input");
    both.type = "checkbox";
    const bothLab = el("label", "pj-switch-carry");
    bothLab.append(both, el("span", "who", t("Sync both ways")));
    bothLab.title = t("Either side may be the source. If both changed, nothing is written.");
    body.append(bothLab);
    if (plan.relay) {
      const lab = el("label", "pj-switch-carry");
      carryBox = el("input");
      carryBox.type = "checkbox";
      carryBox.checked = true;
      const words = el("span", "who");
      words.append(el("span", "name", t("Continue the newest conversation")), el("span", "sub", plan.relay.title || t("(no prompt)")));
      lab.append(carryBox, words);
      body.append(lab);
    }
    const unsupported = rows.filter((it) => it.action === "unsupported").length;
    if (unsupported) body.append(el("p", "hint", t("{n} item can't be carried yet; everything else is.", { n: unsupported })));

    const work = rows.some((it) => it.action === "add" || it.action === "change") || !!plan.relay;
    const bar = el("div", "bar");
    const cancel = el("button", "text", t("Cancel"));
    cancel.type = "button";
    cancel.onclick = () => closeModal();
    const go = el("button", "primary");
    go.type = "button";
    go.textContent = t("Switch to {agent}", { agent: plan.toName });
    go.disabled = !work;
    if (carryBox && !rows.some((it) => it.action === "add" || it.action === "change")) {
      // the conversation is the only thing to carry: unticking it leaves nothing,
      // unless every conversation is being imported
      const onlyTalk = () => { go.disabled = !fullBox.checked && !carryBox.checked; };
      carryBox.onchange = onlyTalk;
      fullBox.onchange = () => { carryBox.disabled = fullBox.checked; onlyTalk(); };
    } else {
      fullBox.onchange = () => { if (carryBox) carryBox.disabled = fullBox.checked; };
    }
    go.onclick = async () => {
      go.disabled = true;
      go.classList.add("busy");
      try {
        const send = (retry) => api("projects/switch", { cwd: p.cwd, from: plan.from, to: plan.to, carry: !!carryBox?.checked && !fullBox.checked, full: fullBox.checked, mode: mode.value, incremental: inc.checked, bidirectional: both.checked, retry });
        const r = await send("");
        const undone = (r.steps || []).filter((s) => !s.done);
        const tally = r.tally ? t("{source} source, {written} written, {skipped} skipped, {failed} failed", r.tally) : "";
        const steps = (r.steps || []).map((s) => t(s.done ? "{name} done" : "{name} not done", { name: t(stepName(s.name)) })).join(" · ");
        const doneSteps = (r.steps || []).filter((s) => s.done).length;
        const progress = r.steps?.length ? t("{done} of 6 steps", { done: doneSteps }) : "";
        const askRestart = () => {
          body.replaceChildren(restartNote(plan));
          const done = el("button", "primary", t("Done"));
          done.type = "button";
          done.onclick = () => closeModal();
          bar.replaceChildren(el("span", "grow"), done);
          done.focus({ preventScroll: true });
        };
        if (!undone.length && !r.restart) closeModal();
        else if (!undone.length && r.restart) askRestart();
        else {
          const again = el("div", "list");
          for (const s of undone) {
            const b = el("button", "text", t("Retry {step}", { step: t(stepName(s.name)) }));
            b.type = "button";
            b.onclick = async () => {
              b.disabled = true;
              try {
                const next = await send(s.name);
                if ((next.steps || []).every((x) => x.done || x.name !== s.name)) b.remove();
                if (!again.childElementCount) {
                  if (next.restart) askRestart();
                  else closeModal();
                }
              } catch (err) { b.disabled = false; status(err.message, "err"); }
            };
            again.append(b);
          }
          body.replaceChildren(again);
        }
        status([t("Gave this project to {agent}", { agent: plan.toName }), progress, steps, tally].filter(Boolean).join(" · "), "ok");
        await load();
        if (r.session && !r.project) reveal({ agent: r.session.agent, id: r.session.id }, p.cwd);
      } catch (e) {
        go.disabled = false;
        go.classList.remove("busy");
        status(e.message, "err");
      }
    };
    bar.append(el("span", "grow"), cancel, go);
    ed.append(head, body, bar);
    openModal(ed);
    (work ? go : cancel).focus({ preventScroll: true });
  }

  // syncPick is the project's incremental sync control (F-303): it says
  // whether the source has conversations or changes the target was not
  // given yet, and runs the incremental ferry when it has.
  function syncPick(p) {
    const s = p.sync;
    if (!p.fork || !s) return null;
    const n = (Number(s.new) || 0) + (Number(s.changed) || 0);
    const b = el("button", "text pj-sync");
    b.type = "button";
    if (s.state === "new") {
      b.textContent = t("Sync {n} new", { n });
      b.title = [t("From {agent}", { agent: agentName(p, s.from || p.fork.from) }), s.changed ? t("Changed: {n}", { n: s.changed }) : ""].filter(Boolean).join(" · ");
    } else if (s.state === "partial") {
      b.textContent = t("Partial · sync again");
      b.title = s.note || t("Partial result");
    } else {
      b.textContent = t("Up to date · {when}", { when: s.at ? shownWhen({ last: s.at }) : "" });
      b.title = t("Only what changed");
      b.disabled = true;
      return b;
    }
    b.onclick = async (e) => {
      e.stopPropagation();
      b.disabled = true;
      const label = b.textContent;
      b.textContent = t("Syncing…");
      const from = s.from || p.fork.from, to = s.to || p.fork.to;
      const target = (data?.targets || []).find((a) => a.agent === to) || {};
      const listed = !!target.project, talk = !!target.talk;
      const incremental = s.state !== "partial";
      try {
        const r = await api("projects/switch", { cwd: p.cwd, from, to, project: listed, full: talk, mode: "share", incremental, bidirectional: false, retry: "" });
        const plan = { from, to, fromName: lookOf(from).name, toName: lookOf(to).name, items: r.items || [], stats: r.stats };
        open.add(p.cwd);
        agent = to;
        await load();
        ferryDone(plan, r, r.dir || p.cwd, p);
      } catch (err) {
        b.disabled = false;
        b.textContent = label;
        status(err.message, "err");
      }
    };
    return b;
  }

  // leavePick stops a two-way link without taking back what was written
  // (F-309). The direction is named on the button, not only in the title.
  function leavePick(p) {
    if (!p.sync?.bidirectional) return null;
    const b = el("button", "text pj-leave", t("Stop syncing both ways"));
    b.type = "button";
    b.title = t("Stops two-way sync. What was already written stays.");
    b.onclick = async (e) => {
      e.stopPropagation();
      b.disabled = true;
      try {
        await api("projects/switch", { cwd: p.cwd, from: p.sync.from, to: p.sync.to, leave: true });
        status(t("Stopped syncing both ways"), "ok");
        await load();
      } catch (err) {
        b.disabled = false;
        status(err.message, "err");
      }
    };
    return b;
  }

  // undoPick puts the project back as it was before its newest switch:
  // files restored, copied skills taken away, the carried conversation
  // removed.
  function undoPick(p) {
    const b = el("button", "text pj-undo", t("Undo switch"));
    b.type = "button";
    b.title = t("Put the project back as it was before it was given to {agent}", { agent: agentName(p, p.fork.to) });
    b.onclick = async (e) => {
      e.stopPropagation();
      b.disabled = true;
      try {
        await api("projects/switch/undo", { cwd: p.cwd });
        status(t("Put the project back as it was"), "ok");
        await load();
      } catch (err) {
        b.disabled = false;
        status(err.message, "err");
      }
    };
    return b;
  }

  function agentChips(p) {
    const box = el("span", "pj-agents");
    for (const a of asList(p.agents)) {
      const c = el("span", "pj-agent");
      c.append(icon(a.icon), el("span", "", a.name), el("em", "", String(a.count)));
      box.append(c);
    }
    return box;
  }

  function row(p) {
    // the picked agent's sessions of this project: its count, its newest
    // session (the one carried on) and its newest few, not every agent's
    const mine = agentOf(p);
    const latest = (mine ? mine.latest : p.latest) || {};
    const count = mine ? mine.count : p.sessions;
    const recent = asList(mine ? mine.recent : p.recent);
    const g = el("div", "sm-group pj-group");
    const r = el("div", "row sm-folder pj-row");
    r.dataset.cwd = p.cwd;
    const fold = el("button", "fold");
    fold.type = "button";
    fold.setAttribute("aria-expanded", String(open.has(p.cwd)));
    const words = el("span", "sm-fwords");
    const line = el("span", "sm-fline");
    const title = p.unattributed ? t("Not attributed") : (p.name || baseName(p.cwd));
    const sub = p.unattributed ? t("No folder was recorded, so these sessions are not filed under a project") : [whereOf(p.cwd), p.remote].filter(Boolean).join(" · ");
    line.append(el("span", "name", title), el("span", "sub sm-path", sub));
    if (p.fork?.from) {
      const badge = el("span", "note pj-src", t("From {agent}", { agent: agentName(p, p.fork.from) }) + (p.sync?.bidirectional ? " ⇄" : ""));
      const parts = [t("From {agent}", { agent: agentName(p, p.fork.from) })];
      if (p.fork.at) parts.push(String(shownWhen({ last: p.fork.at })));
      if (p.fork.sessions) parts.push(t("{n} sessions", { n: p.fork.sessions }));
      if (p.fork.native === "confirmed") parts.push(t("Native visibility confirmed in the target agent."));
      else if (p.fork.native === "partial" || p.fork.native === "none") parts.push(t("Native visibility not confirmed in the target agent."));
      if (p.sync?.bidirectional) parts.push(t("Sync both ways"));
      badge.title = parts.join(" · ");
      badge.prepend(icon(p.fork.fromIcon || (data?.looks?.[p.fork.from]?.icon) || "generic"));
      line.append(badge);
    }
    words.append(line, agentChips(p));
    fold.append(svg(CHEV_R, 10, 1.6), words);
    fold.onclick = () => {
      if (open.has(p.cwd)) open.delete(p.cwd); else open.add(p.cwd);
      redraw();
    };
    const when = el("span", "sm-when");
    when.append(el("span", "sm-ago", shownWhen(latest)));
    when.append(el("span", "note", t(count === 1 ? "{n} session" : "{n} sessions", { n: count })));
    r.append(fold, when);
    if (latest.carry?.length && !p.unattributed) r.append(carryPick(p, latest));
    const sw = switchPick(p);
    if (sw) r.append(sw);
    const ferry = ferryPick(p);
    if (ferry) r.append(ferry);
    const sync = syncPick(p);
    if (sync) r.append(sync);
    const leave = leavePick(p);
    if (leave) r.append(leave);
    if (p.fork) r.append(undoPick(p));
    r.title = p.remote ? p.cwd + " · " + p.remote : p.cwd;
    g.append(r);
    if (open.has(p.cwd)) {
      for (const s of recent) g.append(sessionRow(p, s));
      if (count > recent.length) {
        const more = el("button", "text pj-more");
        more.type = "button";
        more.textContent = t("See every session in Sessions");
        more.onclick = (e) => reveal(latest, p.cwd, e);
        g.append(more);
      }
    }
    return g;
  }

  // sessionRow opens the Sessions page on a session of the project.
  function sessionRow(p, s) {
    const row = el("div", "row pj-sess");
    const b = el("button", "pj-sess-open");
    b.type = "button";
    b.append(icon(asList(p.agents).find((a) => a.agent === s.agent)?.icon || "generic"));
    const who = el("div", "who");
    who.append(el("div", "name", s.title || t("(no prompt)")));
    who.append(el("div", "sub", [agentName(p, s.agent), shownWhen(s)].filter(Boolean).join(" · ")));
    b.append(who);
    b.onclick = (e) => reveal(s, p.cwd, e);
    row.append(b, projectView(p, s));
    return row;
  }

  // projectView opens the conversation on this page. The row's own click
  // still opens Sessions; this button does not.
  function projectView(p, s) {
    const b = el("button", "text sess-view");
    b.type = "button";
    b.textContent = t("Show conversation");
    b.title = s.transcript ? t("Show this conversation") : t("This agent's conversation cannot be read yet");
    b.onclick = (e) => {
      e.stopPropagation();
      agentferry.call("sessions", "view", { agent: s.agent, id: s.id, title: s.title, transcript: !!s.transcript });
    };
    return b;
  }

  // reveal opens the project's session in the Sessions page, the page's
  // own reveal doing the rest.
  function reveal(s, cwd, e) {
    agentferry.call("sessions", "reveal", { agent: s.agent, id: s.id, cwd }, e);
  }

  function timelineBody() {
    const box = el("div", "sm-body pj-body");
    const list = el("div", "list sm-folders");
    const rows = Array.isArray(timeline) ? timeline : [];
    if (!rows.length) {
      box.append(el("div", "empty-state", t("No conversations yet")));
      return box;
    }
    for (const s of rows) {
      const row = el("div", "row pj-sess");
      const b = el("button", "pj-sess-open");
      b.type = "button";
      const who = el("div", "who");
      who.append(el("div", "name", s.title || s.id || t("(no prompt)")));
      who.append(el("div", "sub", [s.agent, shownWhen(s)].filter(Boolean).join(" · ")));
      b.append(who);
      b.onclick = () => agentferry.call("sessions", "view", { agent: s.agent, id: s.id, title: s.title || s.id, transcript: !!s.transcript });
      row.append(b);
      list.append(row);
    }
    box.append(list);
    return box;
  }

  function body() {
    const box = el("div", "sm-body pj-body");
    if (failed) {
      box.append(el("div", "empty-state", failed));
      return box;
    }
    if (!data) {
      const l = el("div", "list sm-group pj-skel-list");
      for (let i = 0; i < 5; i++) {
        const r = el("div", "row pj-skel");
        r.append(el("span", "skeleton sk-title"), el("span", "skeleton sk-sub"));
        l.append(r);
      }
      box.append(l);
      return box;
    }
    if (consentApplies()) {
      box.append(consentCard());
      return box;
    }
    if (timelineOn) return timelineBody();
    const list = shown();
    if (!list.length) {
      const e = el("div", "empty-state");
      if (query) e.append(el("span", "", t("No project matches.")));
      else if (agent) e.append(el("b", "", t("No project of {agent}'s yet", { agent: lookOf(agent).name })), el("span", "", t("Its sessions show up here by the folder they ran in.")));
      else e.append(el("b", "", t("No projects yet")), el("span", "", t("The sessions of the agents on this computer show up here, by the folder they ran in.")));
      box.append(e);
      return box;
    }
    const tree = el("div", "list sm-folders sm-tree");
    for (const p of list.slice(0, drawn)) tree.append(row(p));
    if (drawn < list.length) {
      const more = el("button", "text sess-page-more sm-more-folders");
      more.type = "button";
      const label = () => t("Show {n} more", { n: Math.min(SM_PAGE, list.length - drawn) });
      more.textContent = label();
      more.onclick = () => {
        const next = Math.min(list.length, drawn + SM_PAGE);
        more.before(...list.slice(drawn, next).map(row));
        drawn = next;
        if (drawn >= list.length) more.remove();
        else more.textContent = label();
      };
      tree.append(more);
    }
    box.append(tree);
    return box;
  }

  // scanLine is the scan status on the Projects page: how many store
  // folders were looked at, how many session files were read, how many
  // were not recognized, and when the scan ran.
  function scanText() {
    const files = Number(prog && prog.files) || 0;
    const done = Number(prog && prog.done) || 0;
    return files > 0
      ? t("Scanning sessions on this computer · {done} of {files} files", { done, files })
      : t("Scanning sessions on this computer…");
  }

  function scanProgress() {
    if (!scanning) return null;
    const p = el("p", "hint pj-scanning");
    p.setAttribute("role", "status");
    const spin = el("span", "pj-spin");
    spin.setAttribute("aria-hidden", "true");
    const text = el("span", "pj-scan-text", scanText());
    p.append(spin, text);
    return p;
  }

  // paintScan keeps the spinner turning while the file count changes.
  // Rebuilding the row on every poll would restart the motion.
  function paintScan() {
    if (!page) return;
    const row = page.querySelector(".pj-scanning");
    if (!scanning || !row) {
      draw();
      return;
    }
    const text = row.querySelector(".pj-scan-text");
    if (text) text.textContent = scanText();
  }

  function scanLine() {
    if (!scan || consentApplies()) return null;
    const dirs = (scan.agents || []).reduce((n, a) => n + ((a.roots || []).length), 0);
    const p = el("p", "hint pj-scan");
    p.textContent = t("{dirs} folders · {files} session files · {read} read · {unrecognized} unrecognized", {
      dirs, files: scan.files || 0, read: scan.readable || 0, unrecognized: scan.unrecognized || 0,
    });
    if (scan.scanned_at) p.title = scan.scanned_at;
    return p;
  }

  function draw() {
    if (!page) return;
    if (!data && !failed) {
      page.replaceChildren(...[head(), scanProgress(), body()].filter(Boolean));
      return;
    }
    // a new query draws the first page of the list again
    if (shownFor !== query) {
      shownFor = query;
      drawn = 0;
    }
    if (!drawn) drawn = Math.min(SM_PAGE, shown().length);
    const h = head();
    h.classList.add("pj-head");
    const scanRow = scanLine();
    const progRow = scanProgress();
    page.replaceChildren(h, ...(progRow ? [progRow] : []), ...(scanRow ? [scanRow] : []), ...(data && !consentApplies() ? [scopeBar()] : []), body());
  }

  // redraw draws the list again over the one there, leaving the filter
  // field as it is (and what was typed in it)
  function redraw() {
    if (!page) return;
    const list = shown(), sum = page.querySelector(".pj-sum");
    if (!drawn) drawn = Math.min(SM_PAGE, list.length);
    if (sum) sum.textContent = consentApplies() ? "" : projectSummary(list);
    const old = page.querySelector(".pj-body"), fresh = body();
    if (old) old.replaceWith(fresh); else page.append(fresh);
  }

  ctx.slots.add("page", {
    key: "projects",
    title: "Projects",
    mount(main) { page = main; },
    open: () => { if (data) safeDraw(); return load(); },
    relang: () => { if (data) draw(); },
  });
});
