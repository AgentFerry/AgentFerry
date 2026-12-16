// Keep accounts apart from Claude Code (#9811): the Claude provider's
// accounts all kept in agentferry's own folders, and Claude Code's own sign-in
// on this computer never read or switched (provider.SetClaudeIsolated
// through provider/isolated). It takes effect at once, as Only switch
// does. app.js imports this when a Claude editor's Advanced draws
// (apartRow), and chooseSheet when Claude's sign-in opens, so it
// weighs nothing on the core or on any other sign-in. With Only switch on, the
// opposite ask, it isn't offered.
window.apartField = function (p) {
  const [l, c] = tick(t("Keep accounts apart from Claude Code"), !!p.isolated);
  c.onchange = () => accountAction("provider/isolated", { id: p.id, isolated: c.checked },
    t(c.checked ? "agentferry no longer reads or switches Claude Code's own sign-in" : "agentferry reads and switches Claude Code's sign-in again"));
  return field(t("Claude Code's sign-in"), l, t("agentferry never reads or switches Claude Code's own sign-in: each account is signed in in agentferry, and the order only says which the gateway uses first."));
};

// Download Claude Code automatically (Alex on Discord): on by default, so a
// user who never touches it keeps agentferry's download when this computer has
// no Claude Code. Off, agentferry downloads none and runs only a claude the
// user installed (settings' claudeCodeNoDownload, claudecode.DownloadOff),
// and offers to delete the copy it downloaded before: agentferry's cache
// folder, never a claude of the user's (claudecode.Remove). bare: the
// switch alone, with no field's name, for Claude's sign-in (claudeDlRow).
window.claudeDlField = function (bare) {
  const box = el("div", "stack claude-dl");
  const draw = () => {
    const [l, c] = tick(t("Download Claude Code automatically"), !prefs.claudeCodeNoDownload);
    c.onchange = () => save("settings/claude-code-download", { on: c.checked },
      c.checked ? "agentferry downloads Claude Code when this computer has none" : "agentferry no longer downloads Claude Code");
    box.replaceChildren(l);
    if (prefs.claudeCodeNoDownload && prefs.claudeCodeKept) {
      const del = el("button", "text danger", t("Delete downloaded Claude Code"));
      del.onclick = () => save("claude-code/remove", {}, "Deleted the Claude Code agentferry downloaded");
      box.append(del);
    }
  };
  const save = async (path, body, ok) => {
    try {
      prefs = state.settings = await writingPrefs(api(path, body));
      status(t(ok));
    } catch (e) { statusTErr(e); }
    draw();
  };
  draw();
  return bare ? box : field("Claude Code", box); // a name, the same in every language
};
// claudeDlRow: the same switch in Claude's sign-in sheet (chooseSheet),
// under its proxy (Alex on Discord): a user with no Claude subscription
// yet has no editor to find it in, and that sign-in is where agentferry
// downloads Claude Code. Settings not read yet, it comes in once they are.
window.claudeDlRow = function () {
  if (prefs) return claudeDlField(true);
  const at = el("span");
  loadSettings().then(() => { if (at.isConnected && prefs) at.replaceWith(claudeDlField(true)); }, () => {});
  return at;
};
window.claudeRows = async function (p, at) {
  if (!prefs) await loadSettings().catch(() => {});
  if (at.isConnected) at.replaceWith(...(p.switchOnly ? [] : apartField(p)), ...(prefs ? claudeDlField() : []));
};
