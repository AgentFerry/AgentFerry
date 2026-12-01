/* AgentFerry dashboard — no build step, no external assets. */
(() => {
  "use strict";

  const DEMO = Boolean(window.__FERRY_DEMO__);
  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

  const ICONS = {
    search:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.5 4.5"/></svg>',
    refresh:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20 11a8 8 0 1 0-2.3 6.3"/><path d="M20 4v7h-7"/></svg>',
    close:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="m6 6 12 12M18 6 6 18"/></svg>',
    stack:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linejoin="round"><path d="m12 3 8 4.5-8 4.5-8-4.5L12 3Z"/><path d="m4 12 8 4.5 8-4.5"/><path d="m4 16.5 8 4.5 8-4.5"/></svg>',
    route:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><circle cx="6" cy="18" r="2.2"/><circle cx="18" cy="6" r="2.2"/><path d="M8 18h5a4 4 0 0 0 4-4V8"/></svg>',
    grid:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><rect x="14" y="14" width="6" height="6" rx="1"/></svg>',
    radar:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="3.4"/><path d="M12 4v4M20 12h-4M12 20v-4M4 12h4"/></svg>',
    arrow:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12h15M14 6l6 6-6 6"/></svg>',
    check:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12 4.5 4.5L19 7"/></svg>',
    export:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v11"/><path d="m8 10 4 4 4-4"/><path d="M5 19h14"/></svg>',
    copy:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M15 9V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h3"/></svg>',
    lock:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="5" y="10" width="14" height="10" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/></svg>',
    scan:
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><path d="M4 8V5a1 1 0 0 1 1-1h3M20 8V5a1 1 0 0 0-1-1h-3M4 16v3a1 1 0 0 0 1 1h3M20 16v3a1 1 0 0 1-1 1h-3"/><path d="M8 12h8"/></svg>',
  };

  const state = {
    bootstrap: null,
    sessions: [],
    agents: [],
    projects: [],
    links: [],
    query: "",
    agent: "all",
    project: "all",
    chip: "all",
    selectedId: null,
    detail: null,
    view: "library",
    hits: null,
    loading: false,
    scanning: false,
    scanTimer: null,
    searchTimer: null,
    searchSeq: 0,
    migrate: null,
    migrateSeq: 0,
    toastTimer: null,
  };

  const agentMap = new Map();

  function esc(value) {
    return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
      "&": "&amp;",
      "<": "&lt;",
      ">": "&gt;",
      '"': "&quot;",
      "'": "&#39;",
    })[ch]);
  }

  function agentInfo(id) {
    return (
      agentMap.get(id) || {
        id,
        name: id,
        color: "#93a09a",
        vendor: "",
        capabilities: {},
        installed: true,
        sessions: 0,
      }
    );
  }

  const MONO = {
    "claude-code": "C",
    codex: "X",
    cursor: "Cu",
    codebuddy: "CB",
    workbuddy: "WB",
    "deepseek-harness": "DS",
    pi: "π",
    "qwen-code": "Q",
    "kimi-code": "K",
    "gemini-cli": "G",
    "copilot-cli": "GH",
    opencode: "O",
    cline: "CL",
    "roo-code": "R",
    continue: "CO",
    aider: "A",
    goose: "G",
    crush: "CR",
    zed: "Z",
    "vscode-chat": "VS",
    windsurf: "W",
    trae: "T",
    qoder: "Q",
    kiro: "K",
    antigravity: "AG",
    "mimo-code": "M",
    amp: "A",
    "t3-code": "T3",
    devin: "D",
    custom: "•",
  };

  function mono(id) {
    return MONO[id] || String(agentInfo(id).name || id).slice(0, 2).toUpperCase();
  }

  function agentStyle(id) {
    return `--agent:${agentInfo(id).color || "#93a09a"}`;
  }

  function icon(name) {
    return ICONS[name] || "";
  }

  function hydrateIcons() {
    $$("[data-icon]").forEach((el) => {
      el.innerHTML = icon(el.dataset.icon);
    });
  }

  function fmtWhen(iso) {
    if (!iso) return "—";
    const date = new Date(iso);
    if (!Number.isFinite(date.getTime())) return "—";
    const now = new Date();
    const sameDay = date.toDateString() === now.toDateString();
    if (sameDay) {
      return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
    }
    return date.toLocaleDateString([], { month: "short", day: "numeric" });
  }

  function fmtFull(iso) {
    if (!iso) return "—";
    const date = new Date(iso);
    if (!Number.isFinite(date.getTime())) return iso;
    return date.toLocaleString([], {
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  }

  function fmtClock(iso) {
    if (!iso) return "";
    const date = new Date(iso);
    if (!Number.isFinite(date.getTime())) return "";
    return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  }

  function groupLabel(iso) {
    const date = new Date(iso);
    if (!Number.isFinite(date.getTime())) return "Earlier";
    const now = new Date();
    const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const yesterday = new Date(today);
    yesterday.setDate(today.getDate() - 1);
    const week = new Date(today);
    week.setDate(today.getDate() - 7);
    if (date >= today) return "Today";
    if (date >= yesterday) return "Yesterday";
    if (date >= week) return "This week";
    return "Earlier";
  }

  function scoreColor(score) {
    if (score >= 82) return "var(--mint)";
    if (score >= 58) return "var(--gold)";
    return "var(--red)";
  }

  function toast(message, isError = false) {
    const el = $("#toast");
    el.textContent = message;
    el.classList.toggle("is-error", isError);
    el.classList.add("is-show");
    clearTimeout(state.toastTimer);
    state.toastTimer = setTimeout(() => el.classList.remove("is-show"), 3200);
  }

  function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms));
  }

  async function api(path, options = {}) {
    if (DEMO) return demoApi(path, options);
    const response = await fetch(path, {
      headers: { "content-type": "application/json" },
      ...options,
    });
    const data = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(data.error || response.statusText);
    return data;
  }

  /* ── Boot ─────────────────────────────────────────────────────────── */

  async function init() {
    hydrateIcons();
    bindEvents();
    renderSkeletons();
    try {
      await loadBootstrap(false);
    } catch (error) {
      renderEmpty(
        "Could not read the local index",
        error instanceof Error ? error.message : String(error),
      );
      return;
    }
    if (DEMO) {
      const first = state.sessions[0];
      if (first && !window.__FERRY_DEMO_LIST__) openSession(first.id);
      return;
    }
    if (!state.bootstrap.scannedAt) {
      startScan();
    } else if (state.bootstrap.scan && state.bootstrap.scan.running) {
      state.scanning = true;
      updateScanUI();
      pollScan();
    }
  }

  async function loadBootstrap(preserveSelection = true) {
    const data = await api("/api/bootstrap");
    state.bootstrap = data;
    state.sessions = data.sessions || [];
    state.agents = data.agents || [];
    state.projects = data.projects || [];
    state.links = data.links || [];
    agentMap.clear();
    for (const agent of state.agents) agentMap.set(agent.id, agent);

    const app = data.app || {};
    $("#version").textContent = app.version || "0.1.0";
    const dir = $("#data-dir");
    dir.textContent = app.dataDir || "~/.agentferry";
    dir.title = app.dataDir || "";
    $("#nav-sessions").textContent = data.totalSessions ?? state.sessions.length;
    $("#nav-ferries").textContent = state.links.length;
    $("#nav-agents").textContent = state.agents.filter((a) => a.installed).length;
    $("#agent-total").textContent = state.agents.filter((a) => a.installed).length;

    renderAgentFilters();
    renderProjectOptions();
    renderHero();
    renderFerries();
    renderAgents();
    if (state.query.trim()) await runSearch();
    else renderSessions();
    if (preserveSelection && state.selectedId) {
      if (state.sessions.some((s) => s.id === state.selectedId)) {
        await openSession(state.selectedId, true);
      } else {
        closeDetail();
      }
    }
  }

  /* ── Rail & header ────────────────────────────────────────────────── */

  function renderAgentFilters() {
    const wrap = $("#agent-filters");
    const all = state.sessions.length;
    const rows = state.agents
      .filter((a) => a.installed || a.sessions > 0)
      .sort((a, b) => {
        if (a.sessions !== b.sessions) return b.sessions - a.sessions;
        return a.name.localeCompare(b.name);
      });
    const buttons = [
      `<button class="agent-filter ${state.agent === "all" ? "is-active" : ""}" data-agent="all">
        <span class="agent-dot" style="--agent:#ff6b35"></span>
        <span class="label">All agents</span>
        <span class="count">${all}</span>
      </button>`,
      ...rows.map(
        (agent) => `<button class="agent-filter ${state.agent === agent.id ? "is-active" : ""} ${!agent.installed ? "is-dim" : ""}" data-agent="${esc(agent.id)}" style="${agentStyle(agent.id)}">
          <span class="agent-dot"></span>
          <span class="label">${esc(agent.name)}</span>
          <span class="count">${agent.sessions || 0}</span>
        </button>`,
      ),
    ];
    if (!rows.length) {
      buttons.push('<div class="empty-mini" style="padding:8px 10px">No agent stores detected yet.</div>');
    }
    wrap.innerHTML = buttons.join("");
  }

  function renderProjectOptions() {
    const select = $("#project-select");
    const current = state.project;
    const projects = state.projects || [];
    const options = [
      `<option value="all">All projects (${state.sessions.length})</option>`,
      ...projects.map(
        (project) =>
          `<option value="${esc(project.path || project.name)}">${esc(project.name)} (${project.count})</option>`,
      ),
    ];
    select.innerHTML = options.join("");
    const exists = [...select.options].some((option) => option.value === current);
    select.value = exists ? current : "all";
    if (!exists) state.project = "all";
  }

  function renderHero() {
    const detected = state.agents.filter((a) => a.installed).length;
    const links = state.links.length;
    $("#hero-title").textContent =
      state.agent === "all" ? "Sessions" : agentInfo(state.agent).name;
    $("#hero-sub").textContent =
      state.agent === "all"
        ? `${state.sessions.length} conversations from ${detected} agent${detected === 1 ? "" : "s"} on this machine. Original stores stay untouched.`
        : `${state.sessions.filter((s) => s.agent === state.agent).length} conversations indexed from ${agentInfo(state.agent).name}.`;
    $("#hero-metrics").innerHTML = [
      ["Sessions", state.sessions.length],
      ["Agents", detected],
      ["Ferries", links],
    ]
      .map(
        ([label, value]) => `<div class="metric"><div class="metric-value">${value}</div><div class="metric-label">${label}</div></div>`,
      )
      .join("");
    const scanned = state.bootstrap?.scannedAt;
    $("#scan-label").textContent = scanned ? `Scanned ${fmtWhen(scanned)}` : "Ready to scan";
    $("#scan-dot").className = "status-dot";
  }

  function renderChips() {
    const chips = [
      ["all", "All sessions"],
      ["ferried", "Ferried"],
      ["tools", "With tools"],
      ["week", "Last 7 days"],
    ];
    $("#filter-chips").innerHTML = chips
      .map(
        ([value, label]) =>
          `<button class="chip ${state.chip === value ? "is-active" : ""}" data-chip="${value}">${label}</button>`,
      )
      .join("");
  }

  /* ── Session list ─────────────────────────────────────────────────── */

  function matchesChip(session) {
    if (state.chip === "ferried") {
      return state.links.some((link) => link.sourceSessionId === session.id);
    }
    if (state.chip === "tools") return (session.toolCallCount || 0) > 0;
    if (state.chip === "week") {
      const t = Date.parse(session.updatedAt);
      return Number.isFinite(t) && Date.now() - t < 7 * 864e5;
    }
    return true;
  }

  function filteredSessions() {
    return state.sessions
      .filter((session) => {
        if (state.agent !== "all" && session.agent !== state.agent) return false;
        if (state.project !== "all") {
          const key = session.project?.path || session.project?.name;
          if (key !== state.project && session.project?.name !== state.project) return false;
        }
        return matchesChip(session);
      })
      .slice()
      .sort((a, b) => String(b.updatedAt).localeCompare(String(a.updatedAt)));
  }

  function sessionRow(session, hit) {
    const agent = agentInfo(session.agent);
    const outgoing = state.links.some((link) => link.sourceSessionId === session.id);
    const incoming = state.links.filter((link) => link.targetSessionId === session.id);
    const selected = state.selectedId === session.id ? "is-selected" : "";
    const project = session.project || {};
    const snippet =
      state.query.trim() && hit && hit.snippet
        ? highlight(hit.snippet, state.query)
        : "";
    return `<button class="session-row ${selected}" data-session="${esc(session.id)}" style="${agentStyle(
      session.agent,
    )}">
      <span class="agent-mono" title="${esc(agent.name)}">${esc(mono(session.agent))}</span>
      <span class="session-main">
        <span class="session-title">
          <span class="text">${esc(session.title)}</span>
          ${outgoing ? '<span class="badge migrated">ferried</span>' : ""}
          ${incoming.length ? '<span class="badge migrated">copy</span>' : ""}
        </span>
        ${
          snippet
            ? `<span class="session-snippet">${snippet}</span>`
            : `<span class="session-meta">
                <span class="agent-name">${esc(agent.name)}</span>
                <span class="dot">·</span>
                <span class="path" title="${esc(project.path || "")}">${esc(
                  project.name || project.path || "no project",
                )}${project.branch ? ` <span class="dot">/</span> ${esc(project.branch)}` : ""}</span>
              </span>`
        }
      </span>
      <span class="session-stats">
        <span class="stat"><b>${session.messageCount ?? 0}</b><span>msgs</span></span>
        <span class="stat"><b>${session.toolCallCount ?? 0}</b><span>tools</span></span>
        <span class="session-when">${fmtWhen(session.updatedAt)}</span>
      </span>
    </button>`;
  }

  function renderSessions() {
    renderChips();
    const list = $("#session-list");
    if (state.loading) {
      renderSkeletons();
      return;
    }
    let hits;
    if (state.query.trim()) {
      hits = state.hits || [];
    } else {
      hits = filteredSessions().map((session) => ({ session, score: 0, snippet: "" }));
    }
    $("#result-count").textContent = `${hits.length} result${hits.length === 1 ? "" : "s"}`;
    if (!hits.length) {
      if (state.query.trim()) {
        renderEmpty("Nothing on this shelf", `No session matches “${state.query.trim()}”.`);
      } else if (!state.sessions.length) {
        renderEmpty(
          state.scanning ? "Reading your agents" : "Your shelf is empty",
          state.scanning
            ? "Scanning Claude Code, Codex, Cursor and the rest. This only reads local files."
            : "Run a scan to index the conversations already on this machine. Nothing leaves your computer.",
          !state.scanning,
        );
      } else {
        renderEmpty("No sessions in this cut", "Try another agent, project, or filter.");
      }
      return;
    }
    const groups = new Map();
    for (const hit of hits) {
      const label = groupLabel(hit.session.updatedAt);
      if (!groups.has(label)) groups.set(label, []);
      groups.get(label).push(hit);
    }
    const order = ["Today", "Yesterday", "This week", "Earlier"];
    const html = order
      .filter((label) => groups.has(label))
      .map(
        (label) =>
          `<div class="list-group"><div class="group-head">${label}<span>${groups.get(label).length}</span></div>${groups
            .get(label)
            .map((hit) => sessionRow(hit.session, hit))
            .join("")}</div>`,
      )
      .join("");
    list.innerHTML = html;
  }

  function renderSkeletons() {
    const list = $("#session-list");
    if (!list) return;
    list.innerHTML = Array.from({ length: 6 })
      .map(
        () => `<div class="skeleton-row">
          <div class="sk avatar"></div>
          <div><div class="sk title"></div><div class="sk meta"></div></div>
          <div class="sk" style="height:8px;width:100px"></div>
        </div>`,
      )
      .join("");
  }

  function renderEmpty(title, copy, showScan = false) {
    $("#session-list").innerHTML = `<div class="empty">
      <div class="empty-mark">${icon("scan")}</div>
      <h3>${esc(title)}</h3>
      <p>${esc(copy)}</p>
      ${showScan ? '<button class="btn primary" data-scan-cta style="flex:0 0 auto;padding:9px 18px">Scan this machine</button>' : ""}
    </div>`;
  }

  function renderError(error) {
    renderEmpty("Local service unavailable", error.message || String(error));
  }

  function highlight(text, query) {
    const safe = esc(text);
    const terms = String(query)
      .trim()
      .split(/\s+/)
      .filter((term) => term.length > 1)
      .slice(0, 6);
    let out = safe;
    for (const term of terms) {
      const escaped = term.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
      out = out.replace(new RegExp(`(${escaped})`, "gi"), "<mark>$1</mark>");
    }
    return out;
  }

  async function runSearch() {
    const seq = ++state.searchSeq;
    const query = state.query.trim();
    if (!query) {
      state.hits = null;
      renderSessions();
      return;
    }
    state.loading = true;
    renderSessions();
    try {
      const params = new URLSearchParams({ q: query, limit: "200" });
      if (state.agent !== "all") params.set("agent", state.agent);
      if (state.project !== "all") params.set("project", state.project);
      const data = await api(`/api/sessions?${params.toString()}`);
      if (seq !== state.searchSeq) return;
      state.hits = data.hits || [];
    } catch (error) {
      if (seq !== state.searchSeq) return;
      state.hits = [];
      toast(error instanceof Error ? error.message : String(error), true);
    } finally {
      if (seq === state.searchSeq) {
        state.loading = false;
        renderSessions();
      }
    }
  }

  /* ── Detail ───────────────────────────────────────────────────────── */

  async function openSession(id, silent = false) {
    state.selectedId = id;
    document.querySelectorAll(".session-row").forEach((row) => {
      row.classList.toggle("is-selected", row.dataset.session === id);
    });
    $("#detail").classList.add("is-open");
    $("#detail").setAttribute("aria-hidden", "false");
    if (!silent) {
      $("#detail-content").innerHTML = `<div style="padding:40px 0"><div class="sk title" style="width:62%"></div><div class="sk meta" style="width:38%;margin-bottom:18px"></div><div class="sk" style="height:54px;margin-bottom:9px"></div><div class="sk" style="height:54px;margin-bottom:9px"></div><div class="sk" style="height:54px"></div></div>`;
    }
    try {
      const detail = await api(`/api/sessions/${encodeURIComponent(id)}`);
      if (state.selectedId !== id) return;
      state.detail = detail;
      renderDetail(detail);
    } catch (error) {
      if (state.selectedId !== id) return;
      $("#detail-content").innerHTML = `<div class="empty" style="min-height:40vh"><h3>Could not load this session</h3><p>${esc(
        error instanceof Error ? error.message : String(error),
      )}</p></div>`;
    }
  }

  function closeDetail() {
    state.selectedId = null;
    state.detail = null;
    $("#detail").classList.remove("is-open");
    $("#detail").setAttribute("aria-hidden", "true");
    document
      .querySelectorAll(".session-row.is-selected")
      .forEach((row) => row.classList.remove("is-selected"));
  }

  function renderDetail(detail) {
    const session = detail.session;
    const agent = agentInfo(session.agent);
    const counts = detail.counts || {};
    const links = detail.links || {};
    const outgoing = links.outgoing || [];
    const incoming = links.incoming || [];
    const project = session.project || {};
    $("#view-crumb").textContent = session.title;
    const events = session.events || [];
    const timeline = events.length
      ? events.map(renderEvent).join("")
      : `<div class="empty-mini">No transcript events are readable in this store.</div>`;

    const linkHtml = [...outgoing, ...incoming].length
      ? [...outgoing.map((link) => linkRow(link, "out")), ...incoming.map((link) => linkRow(link, "in"))].join("")
      : `<div class="empty-mini">No ferries yet. A copy can live in another agent; this source stays here.</div>`;

    $("#detail-content").innerHTML = `
      <div class="detail-hero" style="${agentStyle(session.agent)}">
        <div class="detail-agent-line"><span class="agent-dot"></span>${esc(agent.name)} <span style="color:var(--faint)">·</span> ${esc(agent.vendor || "")}</div>
        <h2 class="detail-title">${esc(session.title)}</h2>
        <div class="detail-project">
          <code>${esc(project.name || "no project")}</code>
          ${project.branch ? `<span>·</span><span>${esc(project.branch)}</span>` : ""}
          ${project.remote ? `<span>·</span><span>${esc(project.remote)}</span>` : ""}
        </div>
      </div>

      <div class="detail-stats">
        <div class="stat-cell"><div class="k">Messages</div><div class="v">${counts.messages ?? session.messageCount ?? 0}</div></div>
        <div class="stat-cell"><div class="k">Tool calls</div><div class="v">${counts.tools ?? session.toolCallCount ?? 0}</div></div>
        <div class="stat-cell"><div class="k">Reasoning</div><div class="v">${counts.thinking ?? session.thinkingCount ?? 0}</div></div>
        <div class="stat-cell"><div class="k">Last active</div><div class="v">${fmtFull(session.updatedAt)}</div></div>
        <div class="stat-cell"><div class="k">Model</div><div class="v" title="${esc(session.model || "")}">${esc(session.model || "unknown")}</div></div>
        <div class="stat-cell"><div class="k">Source size</div><div class="v">${formatBytes(session.bytes || 0)}</div></div>
      </div>

      <div class="detail-actions">
        <button class="btn primary" data-migrate>Ferry to another agent ${icon("arrow")}</button>
        <button class="btn" data-export>${icon("export")} .md</button>
      </div>

      <div class="detail-section">
        <div class="section-head">Timeline</div>
        <div class="timeline">${timeline}</div>
      </div>

      <div class="detail-section">
        <div class="section-head">Ferries</div>
        ${linkHtml}
      </div>

      <div class="detail-section">
        <div class="section-head">Provenance</div>
        <div class="provenance">
          <div><span>Session</span><code>${esc(session.id)}</code></div>
          <div><span>Store</span><code title="${esc(session.sourcePath)}">${esc(session.sourcePath)}</code></div>
          <div><span>Created</span><code>${fmtFull(session.createdAt)}</code></div>
          <div><span>Redaction</span><code>${detail.redacted ? "on — secrets masked" : "off"}</code></div>
        </div>
      </div>
    `;
  }

  function linkRow(link, direction) {
    const from = agentInfo(link.sourceAgent);
    const to = agentInfo(link.targetAgent);
    return `<div class="link-row" style="${agentStyle(link.targetAgent)}">
      <span class="pill">${direction === "out" ? "out" : "in"}</span>
      <span style="${agentStyle(link.sourceAgent)}">${esc(from.name)}</span>
      <span class="arrow">→</span>
      <span style="${agentStyle(link.targetAgent)}">${esc(to.name)}</span>
      <span class="pill ${link.mode === "native" ? "good" : "warn"}">${link.mode}</span>
      ${link.lossScore != null ? `<span class="muted" style="margin-left:auto">${link.lossScore}/100</span>` : ""}
    </div>`;
  }

  const ROLE_LABEL = {
    user: "User",
    assistant: "Assistant",
    system: "System",
    tool: "Tool",
  };

  function renderEvent(event, index) {
    const kind = event.kind;
    const side = event.sidechain ? "is-sidechain" : "";
    let body = "";
    let iconLabel = "·";
    let label = kind;
    let extraHead = "";
    if (kind === "message") {
      const role = event.role || "assistant";
      iconLabel = role === "user" ? "U" : role === "assistant" ? "A" : "S";
      label = ROLE_LABEL[role] || role;
      const long = (event.text || "").length > 760;
      body = `<div class="event-text ${long ? "clamped" : ""}">${esc(event.text)}</div>${
        long ? '<button class="event-more" data-expand-btn>Show more</button>' : ""
      }`;
      if (event.images) extraHead = `<span class="event-time">${event.images} image${event.images > 1 ? "s" : ""}</span>`;
    } else if (kind === "thinking") {
      iconLabel = "T";
      label = "Reasoning";
      body = `<details class="event-details"><summary>Thought process</summary><div class="event-text">${esc(
        event.text,
      )}</div></details>`;
    } else if (kind === "tool_call") {
      iconLabel = "→";
      label = "Tool call";
      const input =
        typeof event.input === "string" ? event.input : JSON.stringify(event.input ?? {}, null, 2);
      body = `<div class="event-tool"><div class="event-tool-head"><span class="tool-name">${esc(
        event.name,
      )}</span><span style="color:var(--faint)">${esc(event.callId || "")}</span></div><pre>${esc(
        input,
      )}</pre></div>`;
    } else if (kind === "tool_result") {
      iconLabel = "←";
      label = event.isError ? "Tool error" : "Tool result";
      const output = String(event.output || "");
      body = `<details class="event-details"><summary>${event.isError ? "Error output" : "Result output"} · ${output.length.toLocaleString()} chars</summary><div class="event-text">${esc(
        output.slice(0, 12000),
      )}</div></details>`;
    } else if (kind === "file_edit") {
      iconLabel = "F";
      label = "File";
      body = `<div class="event-text"><code style="color:var(--mint)">${esc(event.path)}</code></div>`;
    } else if (kind === "compaction") {
      iconLabel = "K";
      label = "Compaction";
      body = `<details class="event-details"><summary>Compacted context</summary><div class="event-text">${esc(
        event.summary,
      )}</div></details>`;
    } else if (kind === "approval") {
      iconLabel = "P";
      label = "Approval";
      body = `<div class="event-text">${esc(event.action)} → ${esc(event.decision)}</div>`;
    } else if (kind === "subagent") {
      iconLabel = "S";
      label = "Sub-agent";
      body = `<div class="event-text">${esc(event.label || event.childId)}</div>`;
    } else {
      return "";
    }
    return `<div class="event ${kind} ${event.role || ""} ${side}" data-event="${index}">
      <div class="event-icon">${esc(iconLabel)}</div>
      <div class="event-body">
        <div class="event-head"><span class="event-role">${esc(label)}</span><span class="event-time">${fmtClock(
          event.at,
        )}</span>${extraHead}</div>
        ${body}
      </div>
    </div>`;
  }

  /* ── Ferries view ─────────────────────────────────────────────────── */

  function renderFerries() {
    const wrap = $("#ferry-list");
    if (!wrap) return;
    if (!state.links.length) {
      wrap.innerHTML = `<div class="empty" style="min-height:38vh">
        <div class="empty-mark">${icon("route")}</div>
        <h3>No ferries yet</h3>
        <p>Open a session and choose “Ferry to another agent”. The original stays where it is; the target gets a copy with a continuity report.</p>
      </div>`;
      return;
    }
    wrap.innerHTML = state.links
      .map((link) => {
        const source = state.sessions.find((s) => s.id === link.sourceSessionId);
        return `<div class="ferry-card" data-open-session="${esc(link.sourceSessionId)}">
          <div>
            <div class="ferry-title">${esc(source?.title || link.sourceSessionId)}</div>
            <div class="ferry-meta">${esc(link.createdAt.slice(0, 16).replace("T", " "))} · ${
              link.mode
            } · ${esc(link.resumeCommand || link.targetPath || "")}</div>
          </div>
          <div class="ferry-route">
            <span style="${agentStyle(link.sourceAgent)}">${esc(agentInfo(link.sourceAgent).name)}</span>
            <span class="arrow">→</span>
            <span style="${agentStyle(link.targetAgent)}">${esc(agentInfo(link.targetAgent).name)}</span>
          </div>
          <div class="score-pill" title="Continuity score">${link.lossScore ?? "—"}<span>/100</span></div>
        </div>`;
      })
      .join("");
  }

  /* ── Agents view ──────────────────────────────────────────────────── */

  function renderAgents() {
    const detected = state.agents.filter((a) => a.installed);
    const total = state.sessions.length;
    const native = state.agents.filter((a) => a.capabilities?.write === "native").length;
    $("#agent-summary").innerHTML = [
      ["Detected", detected.length],
      ["Indexed sessions", total],
      ["Native writers", native],
      ["Coverage rows", state.agents.length],
    ]
      .map(
        ([label, value]) =>
          `<div class="summary-card"><div class="v">${value}</div><div class="k">${label}</div></div>`,
      )
      .join("");

    const sorted = state.agents
      .slice()
      .sort((a, b) => {
        if (a.installed !== b.installed) return a.installed ? -1 : 1;
        if ((a.sessions || 0) !== (b.sessions || 0)) return (b.sessions || 0) - (a.sessions || 0);
        return a.name.localeCompare(b.name);
      });
    $("#agent-table").innerHTML = `<div class="matrix-head">
        <span>Agent</span><span>Vendor</span><span>Read</span><span>Write</span><span>Status</span><span>Sessions</span>
      </div>${sorted
        .map((agent) => {
          const status = agent.installed
            ? '<span class="pill good">detected</span>'
            : agent.status === "detect"
              ? '<span class="pill warn">detect only</span>'
              : '<span class="pill">not found</span>';
          return `<div class="agent-row ${agent.installed ? "is-installed" : ""}" style="${agentStyle(
            agent.id,
          )}" title="${esc(agent.note || "")}">
            <div class="name"><span class="agent-dot"></span><span class="text">${esc(agent.name)}</span></div>
            <div class="muted">${esc(agent.vendor || "—")}</div>
            <div class="muted">${esc(agent.capabilities?.read || "—")}</div>
            <div class="muted" style="color:${agent.capabilities?.write === "native" ? "var(--mint)" : "var(--faint)"}">${esc(
              agent.capabilities?.write || "none",
            )}</div>
            <div>${status}</div>
            <div class="muted">${agent.sessions || 0}</div>
          </div>`;
        })
        .join("")}`;
  }

  /* ── Views ────────────────────────────────────────────────────────── */

  function switchView(view) {
    state.view = view;
    $$(".nav-item").forEach((item) => item.classList.toggle("is-active", item.dataset.view === view));
    $$(".view").forEach((section) => section.classList.toggle("is-active", section.id === `view-${view}`));
    const labels = {
      library: state.agent === "all" ? "All sessions" : agentInfo(state.agent).name,
      ferries: "Ferries",
      agents: "Adapter coverage",
    };
    $("#view-crumb").textContent = labels[view] || "";
    if (view !== "library") closeDetail();
    if (view === "ferries") renderFerries();
    if (view === "agents") renderAgents();
    $(".main").scrollTop = 0;
  }

  /* ── Scan ─────────────────────────────────────────────────────────── */

  function updateScanUI() {
    $("#scan-btn").disabled = state.scanning;
    $("#refresh-btn").classList.toggle("spinning", state.scanning);
    $("#scan-dot").className = `status-dot ${state.scanning ? "busy" : ""}`;
    $("#scan-label").textContent = state.scanning ? "Scanning local stores…" : state.bootstrap?.scannedAt ? `Scanned ${fmtWhen(state.bootstrap.scannedAt)}` : "Ready to scan";
    $("#scan-banner").hidden = !state.scanning;
    if (state.scanning && !state.sessions.length) renderSessions();
  }

  async function startScan() {
    if (state.scanning) return;
    state.scanning = true;
    updateScanUI();
    if (DEMO) {
      $("#scan-banner-detail").textContent = "Claude Code, Codex, Cursor, CodeBuddy…";
      await sleep(1400);
      state.scanning = false;
      updateScanUI();
      toast("Index refreshed · 10 agents detected");
      return;
    }
    try {
      await api("/api/scan", { method: "POST", body: "{}" });
      pollScan();
    } catch (error) {
      state.scanning = false;
      updateScanUI();
      toast(error instanceof Error ? error.message : String(error), true);
    }
  }

  function pollScan() {
    clearInterval(state.scanTimer);
    state.scanTimer = setInterval(async () => {
      try {
        const status = await api("/api/status");
        if (status.scan?.current) {
          $("#scan-banner-detail").textContent = `Reading ${agentInfo(status.scan.current).name}…`;
        }
        if (!status.scan?.running) {
          clearInterval(state.scanTimer);
          state.scanning = false;
          updateScanUI();
          await loadBootstrap(true);
          toast(`Indexed ${status.stats?.sessions ?? state.sessions.length} sessions`);
        }
      } catch (error) {
        clearInterval(state.scanTimer);
        state.scanning = false;
        updateScanUI();
        toast(error instanceof Error ? error.message : String(error), true);
      }
    }, 1100);
  }

  /* ── Migration modal ──────────────────────────────────────────────── */

  function openMigrate() {
    const detail = state.detail;
    if (!detail) return;
    const targets = (detail.targets || []).filter((target) => target.id !== detail.session.agent);
    if (!targets.length) {
      toast("No migration targets available.", true);
      return;
    }
    const preferred =
      targets.find((target) => target.id === "codex" && target.write === "native") ||
      targets.find((target) => target.write === "native") ||
      targets[0];
    state.migrate = {
      targetId: preferred.id,
      mode: "auto",
      cwd: detail.session.cwd || "",
      loss: preferred.loss,
      result: null,
      busy: false,
    };
    renderMigrateModal();
  }

  function migrateTargets() {
    return (state.detail?.targets || []).filter((target) => target.id !== state.detail.session.agent);
  }

  function currentTarget() {
    return migrateTargets().find((target) => target.id === state.migrate?.targetId);
  }

  function effectiveMode() {
    const target = currentTarget();
    if (!target) return "handoff";
    if (state.migrate?.mode === "native" && target.write === "native") return "native";
    if (state.migrate?.mode === "handoff") return "handoff";
    return target.mode;
  }

  function renderMigrateModal() {
    const detail = state.detail;
    const migrate = state.migrate;
    if (!detail || !migrate) return;
    const targets = migrateTargets();
    const target = currentTarget();
    const mode = effectiveMode();
    const loss = migrate.loss || target?.loss;
    const score = loss?.score ?? 0;
    const sessionAgent = agentInfo(detail.session.agent);

    const targetCards = targets
      .map(
        (item) => `<button class="target-card ${item.id === migrate.targetId ? "is-active" : ""}" data-target="${esc(
          item.id,
        )}" style="${agentStyle(item.id)}">
          <span class="agent-mono">${esc(mono(item.id))}</span>
          <span class="target-text">
            <span class="target-name">${esc(item.name)}</span>
            <span class="target-mode ${item.write === "native" ? "native" : ""}">${
              item.write === "native" ? "native resume" : "handoff packet"
            }</span>
          </span>
        </button>`,
      )
      .join("");

    const lossBody = loss
      ? `<div class="loss-card">
          <div class="loss-top">
            <div class="score-ring" style="--score:${score};--score-color:${scoreColor(score)}">
              <div><strong>${score}</strong><small>continuity</small></div>
            </div>
            <div class="loss-top-text">
              <h3>${mode === "native" ? "Native copy" : "Handoff packet"} → ${esc(target?.name || "")}</h3>
              <p>${
                mode === "native"
                  ? "The target's own session format is written, then you resume there."
                  : "A compact packet is written into the target, and full files are kept beside the index."
              }</p>
            </div>
          </div>
          <div class="loss-lists">
            ${lossColumn("kept", "Kept", loss.preserved)}
            ${lossColumn("changed", "Kept but changed", loss.lossy)}
            ${lossColumn("lost", "Not carried", loss.lost)}
          </div>
          ${loss.notes?.length ? `<div class="loss-note">${esc(loss.notes[0])}</div>` : ""}
        </div>`
      : `<div class="loss-card"><div class="empty-mini">Calculating continuity…</div></div>`;

    const modal = $("#modal-root");
    modal.innerHTML = `<div class="modal-backdrop" data-close-modal>
      <div class="modal" role="dialog" aria-modal="true" aria-label="Ferry session">
        <div class="modal-head">
          <div>
            <div class="eyebrow accent">Fork, don't move</div>
            <h2>Ferry this session</h2>
            <p>${esc(detail.session.title)} · from ${esc(sessionAgent.name)}</p>
          </div>
          <button class="icon-btn ghost" data-close-modal aria-label="Close">${icon("close")}</button>
        </div>
        <div class="modal-body">
          <div class="modal-left">
            <div class="field-label"><span>Destination</span><span>${targets.length} agents</span></div>
            <div class="target-grid">${targetCards}</div>

            <div class="field-label"><span>Mode</span><span>${mode}</span></div>
            <div class="mode-toggle">
              <button class="mode-btn ${migrate.mode === "auto" ? "is-active" : ""}" data-mode="auto">Auto</button>
              <button class="mode-btn ${migrate.mode === "native" ? "is-active" : ""}" data-mode="native" ${
                target?.write !== "native" ? "disabled" : ""
              }>Native</button>
              <button class="mode-btn ${migrate.mode === "handoff" ? "is-active" : ""}" data-mode="handoff">Handoff</button>
            </div>

            <div class="field-label"><span>Working directory</span><span>for resume</span></div>
            <input class="cwd-input" id="cwd-input" value="${esc(migrate.cwd)}" spellcheck="false" />
          </div>
          <div class="modal-right">
            <div class="field-label"><span>Continuity report</span><span>before writing</span></div>
            ${lossBody}
          </div>
        </div>
        <div class="modal-foot">
          <div class="confirm-line">${icon("lock")} Original stays in ${esc(sessionAgent.name)} · nothing deleted</div>
          <div style="display:flex;gap:8px">
            <button class="btn" data-close-modal>Cancel</button>
            <button class="btn primary" data-confirm ${migrate.busy ? "disabled" : ""} style="flex:0 0 auto">${
              migrate.busy ? "Ferrying…" : `Ferry to ${esc(target?.name || "agent")}`
            }</button>
          </div>
        </div>
      </div>
    </div>`;
  }

  function lossColumn(cls, title, items) {
    const list = (items || []).slice(0, 8);
    return `<div class="loss-col ${cls}"><h4>${title}</h4><ul>${
      list.length ? list.map((item) => `<li>${esc(item)}</li>`).join("") : "<li>—</li>"
    }</ul></div>`;
  }

  async function selectTarget(id) {
    if (!state.migrate) return;
    const target = migrateTargets().find((item) => item.id === id);
    if (!target) return;
    state.migrate.targetId = id;
    if (state.migrate.mode === "native" && target.write !== "native") state.migrate.mode = "auto";
    state.migrate.loss = target.loss;
    renderMigrateModal();
    await refreshLoss();
  }

  async function selectMode(mode) {
    const target = currentTarget();
    if (!target) return;
    if (mode === "native" && target.write !== "native") return;
    state.migrate.mode = mode;
    renderMigrateModal();
    await refreshLoss();
  }

  async function refreshLoss() {
    const detail = state.detail;
    const migrate = state.migrate;
    const target = currentTarget();
    if (!detail || !migrate || !target) return;
    const mode = effectiveMode();
    const seq = ++state.migrateSeq;
    if (mode === target.mode) {
      migrate.loss = target.loss;
      renderMigrateModal();
      return;
    }
    try {
      const loss = await api(
        `/api/sessions/${encodeURIComponent(detail.session.id)}/loss?to=${encodeURIComponent(
          target.id,
        )}&mode=${mode}`,
      );
      if (seq !== state.migrateSeq || !state.migrate) return;
      state.migrate.loss = loss;
      renderMigrateModal();
    } catch (error) {
      toast(error instanceof Error ? error.message : String(error), true);
    }
  }

  async function confirmMigrate() {
    const detail = state.detail;
    const migrate = state.migrate;
    const target = currentTarget();
    if (!detail || !migrate || !target || migrate.busy) return;
    const mode = effectiveMode();
    migrate.busy = true;
    renderMigrateModal();
    try {
      const result = await api("/api/migrate", {
        method: "POST",
        body: JSON.stringify({
          sessionId: detail.session.id,
          to: target.id,
          mode,
          cwd: migrate.cwd || undefined,
        }),
      });
      migrate.busy = false;
      migrate.result = result;
      if (result.link) state.links.unshift(result.link);
      $("#nav-ferries").textContent = state.links.length;
      renderMigrateSuccess(result);
    } catch (error) {
      migrate.busy = false;
      renderMigrateModal();
      toast(error instanceof Error ? error.message : String(error), true);
    }
  }

  function renderMigrateSuccess(result) {
    const target = agentInfo(result.target.id);
    const write = result.write || {};
    const command = write.resumeCommand || "";
    const score = result.loss?.score ?? "—";
    $("#modal-root").innerHTML = `<div class="modal-backdrop" data-close-modal>
      <div class="modal" role="dialog" aria-modal="true">
        <div class="success">
          <div class="success-mark">${icon("check")}</div>
          <h2>Ferried to ${esc(target.name)}</h2>
          <p>${
            result.mode === "native"
              ? "A native session was written in the target's store. Resume it with the command below; the original is untouched."
              : "A handoff session and packet were written. The target can continue from the compact context; the original is untouched."
          }</p>
          ${
            command
              ? `<div class="cmd-box"><code>${esc(command)}</code><button class="copy-btn" data-copy="${esc(
                  command,
                )}">Copy</button></div>`
              : `<div class="cmd-box"><code>${esc(write.targetPath || result.handoff?.md || "")}</code></div>`
          }
          <div class="success-meta">
            <span>mode <b>${esc(result.mode)}</b></span>
            <span>continuity <b>${score}/100</b></span>
            <span>source <b>${esc(agentInfo(result.source.agent).name)}</b> · kept</span>
          </div>
          <div style="display:flex;gap:8px;justify-content:center">
            <button class="btn" data-close-modal>Done</button>
            <button class="btn" data-close-modal data-reopen-session="${esc(result.source.id)}">Back to session</button>
          </div>
        </div>
      </div>
    </div>`;
  }

  function closeModal() {
    const hadResult = Boolean(state.migrate?.result);
    state.migrate = null;
    $("#modal-root").innerHTML = "";
    if (hadResult && !DEMO) loadBootstrap(true).catch(() => {});
    if (hadResult && DEMO) {
      renderFerries();
      renderAgentFilters();
    }
  }

  /* ── Export ───────────────────────────────────────────────────────── */

  function exportSession() {
    const detail = state.detail;
    if (!detail) return;
    const session = detail.session;
    const filename = `${session.agent}-${String(session.externalId || "session").replace(
      /[^a-zA-Z0-9._-]+/g,
      "-",
    )}.md`;
    if (!DEMO) {
      const anchor = document.createElement("a");
      anchor.href = `/api/export/${encodeURIComponent(session.id)}?format=md`;
      anchor.download = filename;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      toast("Export started");
      return;
    }
    const body = demoSessionMarkdown(session);
    const blob = new Blob([body], { type: "text/markdown" });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = filename;
    anchor.click();
    setTimeout(() => URL.revokeObjectURL(url), 2000);
    toast("Export started");
  }

  function demoSessionMarkdown(session) {
    const lines = [`# ${session.title}`, "", `- Agent: ${session.agent}`, `- Session: ${session.id}`, ""];
    if (session.cwd) lines.push(`- Working directory: ${session.cwd}`, "");
    for (const event of session.events || []) {
      if (event.kind === "message") {
        lines.push(`## ${event.role === "user" ? "User" : "Assistant"}`, "", event.text, "");
      } else if (event.kind === "thinking") {
        lines.push(`> Reasoning: ${event.text}`, "");
      } else if (event.kind === "tool_call") {
        lines.push(`**Tool** \`${event.name}\``, "", "```json", JSON.stringify(event.input, null, 2), "```", "");
      } else if (event.kind === "tool_result") {
        lines.push(`**Tool result**`, "", "```", String(event.output).slice(0, 4000), "```", "");
      } else if (event.kind === "file_edit") {
        lines.push(`**File** \`${event.path}\``, "");
      }
    }
    return lines.join("\n");
  }

  /* ── Demo API ─────────────────────────────────────────────────────── */

  async function demoApi(path, options = {}) {
    const data = window.__FERRY_DATA__;
    const [rawPath, queryString] = path.split("?");
    const params = new URLSearchParams(queryString || "");
    const bootstrap = data.bootstrap;
    if (rawPath === "/api/bootstrap") return bootstrap;
    if (rawPath === "/api/status") {
      return { scan: { running: false, agents: bootstrap.scan?.agents || [] }, stats: { sessions: bootstrap.sessions.length } };
    }
    if (rawPath === "/api/sessions") {
      const q = (params.get("q") || "").toLowerCase().trim();
      let rows = bootstrap.sessions.slice();
      const agent = params.get("agent");
      const project = params.get("project");
      if (agent && agent !== "all") rows = rows.filter((s) => s.agent === agent);
      if (project && project !== "all") {
        rows = rows.filter((s) => (s.project?.path || s.project?.name) === project);
      }
      let hits;
      if (q) {
        hits = rows
          .map((session) => {
            const hay = `${session.title} ${session.searchText || ""} ${session.project?.name || ""}`.toLowerCase();
            const terms = q.split(/\s+/).filter(Boolean);
            const score = terms.reduce((sum, term) => sum + (hay.split(term).length - 1), 0);
            if (!score) return null;
            const idx = Math.max(0, hay.indexOf(terms[0]) - 50);
            return {
              session,
              score,
              snippet: `${idx > 0 ? "…" : ""}${(session.searchText || session.title).slice(idx, idx + 160)}…`,
            };
          })
          .filter(Boolean)
          .sort((a, b) => b.score - a.score);
      } else {
        hits = rows.map((session) => ({ session, score: 0, snippet: "" }));
      }
      return { query: q, total: hits.length, hits };
    }
    const detailMatch = rawPath.match(/^\/api\/sessions\/([^/]+)$/);
    if (detailMatch) {
      const id = decodeURIComponent(detailMatch[1]);
      return data.details[id] || buildDemoDetail(id);
    }
    const lossMatch = rawPath.match(/^\/api\/sessions\/([^/]+)\/loss$/);
    if (lossMatch) {
      const targetId = params.get("to");
      const mode = params.get("mode");
      const target = data.targets.find((item) => item.id === targetId);
      if (!target) throw new Error("unknown target");
      if (mode === "handoff" && target.mode === "native" && target.handoffLoss) return target.handoffLoss;
      return target.loss;
    }
    if (rawPath === "/api/migrate") {
      await sleep(700);
      const body = JSON.parse(options.body || "{}");
      const detail = data.details[body.sessionId] || buildDemoDetail(body.sessionId);
      const target = data.targets.find((item) => item.id === body.to);
      const mode = body.mode === "handoff" || target.write !== "native" ? "handoff" : "native";
      const loss = mode === "handoff" && target.mode === "native" && target.handoffLoss ? target.handoffLoss : target.loss;
      const id = `${target.id}:demo-${Math.random().toString(16).slice(2, 10)}`;
      return {
        ok: true,
        source: { id: body.sessionId, agent: detail.session.agent, title: detail.session.title },
        target: { id: target.id, name: target.name, write: target.write },
        mode,
        loss,
        write: {
          mode,
          targetAgent: target.id,
          targetSessionId: id,
          targetPath: `~/.${target.id}/sessions/${id.split(":")[1]}.jsonl`,
          resumeCommand:
            target.id === "codex"
              ? `codex resume ${id.split(":")[1]}`
              : target.id === "claude-code"
                ? `claude --resume ${id.split(":")[1]}`
                : undefined,
          note: "Demo ferry — no files were written.",
        },
        link: {
          id: `demo-link-${Date.now()}`,
          sourceSessionId: body.sessionId,
          sourceAgent: detail.session.agent,
          targetSessionId: id,
          targetAgent: target.id,
          mode,
          createdAt: new Date().toISOString(),
          lossScore: loss.score,
          resumeCommand:
            target.id === "codex"
              ? `codex resume ${id.split(":")[1]}`
              : target.id === "claude-code"
                ? `claude --resume ${id.split(":")[1]}`
                : undefined,
        },
        dryRun: false,
      };
    }
    if (rawPath === "/api/scan") return { started: true };
    throw new Error(`Demo mode does not implement ${rawPath}`);
  }

  function buildDemoDetail(id) {
    const data = window.__FERRY_DATA__;
    const session = data.bootstrap.sessions.find((item) => item.id === id);
    return {
      session: { ...session, events: [] },
      links: { outgoing: [], incoming: [] },
      targets: data.targets,
      counts: {
        messages: session?.messageCount || 0,
        tools: session?.toolCallCount || 0,
        thinking: session?.thinkingCount || 0,
        files: 0,
      },
      redacted: true,
    };
  }

  function formatBytes(value) {
    if (!value) return "0 B";
    if (value < 1024) return `${value} B`;
    if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`;
    return `${(value / 1024 / 1024).toFixed(1)} MB`;
  }

  /* ── Events ───────────────────────────────────────────────────────── */

  function bindEvents() {
    $(".nav").addEventListener("click", (event) => {
      const button = event.target.closest("[data-view]");
      if (button) switchView(button.dataset.view);
    });

    $("#agent-filters").addEventListener("click", (event) => {
      const button = event.target.closest("[data-agent]");
      if (!button) return;
      state.agent = button.dataset.agent;
      state.hits = null;
      renderAgentFilters();
      renderHero();
      renderProjectOptions();
      if (state.query.trim()) runSearch();
      else renderSessions();
    });

    $("#filter-chips").addEventListener("click", (event) => {
      const chip = event.target.closest("[data-chip]");
      if (!chip) return;
      state.chip = chip.dataset.chip;
      renderSessions();
    });

    $("#project-select").addEventListener("change", (event) => {
      state.project = event.target.value;
      if (state.query.trim()) runSearch();
      else renderSessions();
    });

    $("#search-input").addEventListener("input", (event) => {
      state.query = event.target.value;
      clearTimeout(state.searchTimer);
      state.searchTimer = setTimeout(() => {
        if (state.query.trim()) runSearch();
        else {
          state.hits = null;
          renderSessions();
        }
      }, 190);
    });

    $("#scan-btn").addEventListener("click", startScan);
    $("#refresh-btn").addEventListener("click", startScan);

    $("#session-list").addEventListener("click", (event) => {
      const cta = event.target.closest("[data-scan-cta]");
      if (cta) {
        startScan();
        return;
      }
      const row = event.target.closest("[data-session]");
      if (row) openSession(row.dataset.session);
    });

    $("#detail-close").addEventListener("click", closeDetail);
    $("#detail-scrim").addEventListener("click", closeDetail);

    $("#detail-content").addEventListener("click", (event) => {
      const expand = event.target.closest("[data-expand-btn]");
      if (expand) {
        const text = expand.previousElementSibling;
        if (text) {
          text.classList.toggle("clamped");
          expand.textContent = text.classList.contains("clamped") ? "Show more" : "Show less";
        }
        return;
      }
      if (event.target.closest("[data-migrate]")) openMigrate();
      if (event.target.closest("[data-export]")) exportSession();
    });

    $("#ferry-list").addEventListener("click", (event) => {
      const card = event.target.closest("[data-open-session]");
      if (card) {
        switchView("library");
        openSession(card.dataset.openSession);
      }
    });

    $("#modal-root").addEventListener("click", (event) => {
      const reopen = event.target.closest("[data-reopen-session]");
      if (reopen) {
        const id = reopen.dataset.reopenSession;
        closeModal();
        setTimeout(() => openSession(id), 150);
        return;
      }
      if (event.target.classList.contains("modal-backdrop")) {
        closeModal();
        return;
      }
      if (event.target.closest("button[data-close-modal]")) {
        closeModal();
        return;
      }
      const target = event.target.closest("[data-target]");
      if (target) {
        selectTarget(target.dataset.target);
        return;
      }
      const mode = event.target.closest("[data-mode]");
      if (mode) {
        selectMode(mode.dataset.mode);
        return;
      }
      if (event.target.closest("[data-confirm]")) {
        confirmMigrate();
        return;
      }
      const copy = event.target.closest("[data-copy]");
      if (copy) {
        navigator.clipboard?.writeText(copy.dataset.copy).then(
          () => toast("Copied"),
          () => toast("Could not copy", true),
        );
      }
    });

    $("#modal-root").addEventListener("input", (event) => {
      if (event.target.id === "cwd-input" && state.migrate) {
        state.migrate.cwd = event.target.value;
      }
    });

    document.addEventListener("keydown", (event) => {
      const tag = (event.target.tagName || "").toLowerCase();
      const typing = tag === "input" || tag === "textarea" || tag === "select";
      if (event.key === "/" && !typing) {
        event.preventDefault();
        $("#search-input").focus();
      }
      if (event.key === "Escape") {
        if ($("#modal-root").children.length) closeModal();
        else if (state.selectedId) closeDetail();
      }
    });
  }

  document.addEventListener("DOMContentLoaded", init);
})();
