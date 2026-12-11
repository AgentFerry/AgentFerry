// Settings › Sync's From Magpie: a Magpie installation's providers, gateway
// keys, settings, library and memory brought into AgentFerry's folder.
// app.js's Settings draws the row through autobackup.js; the work is the
// server's (gui/magpie_import.go over internal/magpieimport), which previews
// before anything is written and merges rather than overwrites unless asked.

let magpieView = null, magpieAt = 0, magpieLoading = false, magpieSaid = "";
let magpieOfferAsked = false;

// magpieImportOnce asks on the first launch, only when a Magpie folder is
// already there. Later and Import both remember the choice.
window.magpieImportOnce = async function magpieImportOnce() {
  if (magpieOfferAsked || mode === "panel" || document.hidden || !$("#modal").hidden) return;
  magpieOfferAsked = true;
  const o = await api("import/magpie/offer").catch(() => null);
  if (!o?.ask || !$("#modal").hidden) return;
  window.magpieFirstAsk(o);
};

// magpieImportRows is the Settings rows: one line naming the folder found
// (or chosen), with Import… or Choose folder….
window.magpieImportRows = function magpieImportRows() {
  const r = el("div", "row pref magpie-import");
  const who = el("div", "who");
  const sub = el("div", "sub wraps magpie-import-where");
  who.append(el("div", "name", t("Import configuration from Magpie")), sub);
  const val = el("div", "val");
  const b = el("button", "text", magpieView?.found ? t("Import…") : t("Choose folder…"));
  b.type = "button";
  b.onclick = (e) => { e.stopPropagation(); magpieAsk(); };
  val.append(b);
  r.append(who, val);
  if (magpieSaid) sub.append(el("div", "sub wraps magpie-import-said", magpieSaid));
  if (!magpieView) {
    sub.append(el("div", "sub", t("Looking for a Magpie installation…")));
    if (Date.now() - magpieAt > 5000) loadMagpie();
  } else if (magpieView.found) {
    sub.append(el("div", "sub wraps", t("Magpie's files in {dir}", { dir: magpieView.shown })));
    sub.append(el("div", "sub wraps", t("Imports LLM provider keys, gateway caller keys, settings, the library and its skills, memory, sign-ins and certificates. Plugins only if you turn that on. What AgentFerry already has stays, unless you choose to replace it.")));
  } else if (magpieView.error) {
    sub.append(el("div", "sub wraps bad", magpieView.error));
  } else {
    sub.append(el("div", "sub", t("No Magpie installation found (looked in ~/.config/magpie)")));
  }
  return [r];
};

function loadMagpie() {
  if (magpieLoading) return;
  magpieLoading = true;
  magpieAt = Date.now();
  api("import/magpie").then((v) => { magpieView = v; }, () => { magpieView = {}; }).finally(() => {
    magpieLoading = false;
    renderSync();
  });
}

// magpieAsk previews the import in the app's own dialog: what would be
// added, merged or replaced, then Import.
function magpieAsk() {
  if (magpieView && !magpieView.found) { magpieChoose(); return; }
  const ed = el("div", "editor restore-ask magpie-import-ask");
  const head = el("div", "ehead");
  head.append(el("b", "", t("Import configuration from Magpie")));
  ed.append(head);
  const where = el("p", "lib-confirm wraps");
  const at = el("span", "magpie-import-from");
  at.textContent = magpieView?.shown || t("your Magpie config folder");
  where.append(t("Imports LLM provider keys, gateway caller keys, settings, the library and its skills, memory, sign-ins and certificates. Plugins only if you turn that on. What AgentFerry already has stays, unless you choose to replace it.") + " ");
  where.append(at);
  ed.append(where);

  // the folder, typed or picked: a browser's page has no picker
  const pathRow = el("label", "magpie-import-path-row");
  pathRow.append(el("span", "", t("Magpie's folder")));
  const path = el("input", "magpie-import-path");
  path.type = "text";
  path.value = magpieView?.source || "";
  path.placeholder = "~/.config/magpie";
  path.spellcheck = false;
  pathRow.append(path);
  ed.append(pathRow);
  const pathOf = () => path.value.trim() || magpieView?.source || "";

  const opts = el("div", "magpie-import-opts");
  const replace = magpieCheck(t("Replace a file both have with Magpie's (the old one is kept)"));
  const plugins = magpieCheck(t("Also import the plugin list and its files"));
  opts.append(replace.row, plugins.row);
  ed.append(opts);

  const out = el("div", "magpie-import-preview");
  ed.append(out);
  const err = el("p", "editor-error", "");
  ed.append(err);
  const bar = el("div", "bar");
  const go = el("button", "text primary", t("Import"));
  const pick = el("button", "text", t("Choose another folder…"));
  pick.onclick = (e) => { e.stopPropagation(); closeConfirmAsk(); magpieChoose(); };
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = cancelAsk;
  go.onclick = async (e) => {
    e.stopPropagation();
    await magpieRun(pathOf(), go, err, { replace: replace.input.checked, plugins: plugins.input.checked });
  };
  bar.append(el("span", "grow"), cancel, pick, go);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  cancel.focus(NO_SCROLL);
  path.onchange = () => magpiePreview(pathOf(), out, err, { replace: replace.input.checked, plugins: plugins.input.checked });
  magpiePreview(pathOf(), out, err, { replace: replace.input.checked, plugins: plugins.input.checked });
}

function magpieCheck(label) {
  const row = el("label", "magpie-import-opt");
  const input = el("input");
  input.type = "checkbox";
  row.append(input, el("span", "", label));
  return { row, input };
}

async function magpiePreview(from, out, err, opts) {
  out.replaceChildren(el("div", "sub", t("Reading Magpie's folder…")));
  try {
    const r = await api("import/magpie/preview", { from, ...opts });
    if (r.error) { out.replaceChildren(); err.textContent = r.error; return; }
    if (!r.added && !r.merged && !r.replaced && !r.kept) { out.replaceChildren(); err.textContent = t("No Magpie folder there"); return; }
    out.replaceChildren(magpieSummary(r));
  } catch (x) {
    out.replaceChildren();
    err.textContent = x.message;
  }
}

// magpieSummary says what a report came to and lists what changes.
function magpieSummary(r) {
  const box = el("div", "magpie-import-list");
  const line = [];
  if (r.added) line.push(t("{n} files added", { n: r.added }));
  if (r.merged) line.push(t("{n} merged", { n: r.merged }));
  if (r.replaced) line.push(t("{n} replaced", { n: r.replaced }));
  if (r.kept) line.push(t("{n} kept", { n: r.kept }));
  if (r.skipped) line.push(t("{n} skipped", { n: r.skipped }));
  box.append(el("div", "sub wraps", line.length ? line.join(" · ") : t("Nothing to import")));
  const shown = (r.items || []).filter((it) => it.action !== "kept");
  for (const it of shown.slice(0, 20)) {
    const row = el("div", "sub magpie-import-item");
    row.append(el("span", "magpie-import-action " + it.action, it.action), el("span", "", it.path));
    if (it.note) row.append(el("span", "sub", " " + it.note));
    box.append(row);
  }
  if (shown.length > 20) box.append(el("div", "sub", t("…and {n} more", { n: shown.length - 20 + (r.more || 0) })));
  return box;
}

// magpieFirstAsk is the first launch: Import opens the confirm dialog,
// Later remembers the choice. Nothing is copied until Import is confirmed.
window.magpieFirstAsk = function magpieFirstAsk(o) {
  const ed = el("div", "editor restore-ask magpie-import-ask");
  const head = el("div", "ehead");
  head.append(el("b", "", t("Import configuration from Magpie")));
  ed.append(head);
  const where = el("p", "lib-confirm wraps");
  where.textContent = t("Magpie is in {dir}. Import its LLM keys and the rest of its configuration?", { dir: o.shown || o.source || "" });
  ed.append(where);
  const list = el("div", "magpie-import-preview");
  for (const line of [
    t("LLM providers and their keys"),
    t("Gateway caller keys"),
    t("Settings"),
    t("Library and skills"),
    t("Memory"),
    t("Sign-ins and certificates"),
    t("Plugins, only when that option is on"),
  ]) list.append(el("div", "sub", line));
  list.append(el("div", "sub wraps", t("What AgentFerry already has stays, unless you choose to replace it.")));
  ed.append(list);
  const bar = el("div", "bar");
  const later = el("button", "text", t("Later"));
  later.type = "button";
  later.onclick = async () => {
    await api("import/magpie/asked", { choice: "later" }).catch(() => {});
    closeConfirmAsk();
  };
  const go = el("button", "text primary", t("Import"));
  go.type = "button";
  go.onclick = async () => {
    await api("import/magpie/asked", { choice: "import" }).catch(() => {});
    magpieView = { found: true, source: o.source, shown: o.shown };
    closeConfirmAsk();
    magpieAsk();
  };
  bar.append(el("span", "grow"), later, go);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  later.focus(NO_SCROLL);
};

async function magpieChoose() {
  try {
    const v = await api("import/magpie/choose", { from: magpieView?.source || "" });
    magpieView = v;
    renderSync();
    if (v.found) magpieAsk();
    else if (v.error) statusErr(new Error(v.error));
  } catch (x) {
    statusErr(x);
  }
}

async function magpieRun(from, go, err, opts) {
  go.disabled = true;
  go.classList.add("busy");
  err.textContent = "";
  try {
    const r = await api("import/magpie/run", { from, ...opts });
    if (r.error) { err.textContent = r.error; go.disabled = false; go.classList.remove("busy"); return; }
    closeConfirmAsk();
    const n = r.added + r.merged + r.replaced;
    magpieSaid = n
      ? t("Imported {n} files. Quit and open AgentFerry again so it reads them.", { n })
      : t("AgentFerry already had everything.");
    refreshAfterSync();
    renderSync();
  } catch (x) {
    err.textContent = x.message;
    go.disabled = false;
    go.classList.remove("busy");
  }
}
