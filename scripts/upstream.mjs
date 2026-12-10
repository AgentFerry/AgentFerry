// What yetone/magpie has done since the commit this repository's engine is
// pinned at. Maintainer tooling: it runs in CI and by hand, never in the
// shipped client, and nothing here is vendored into a build.
//
//   node scripts/upstream.mjs                  what changed
//   node scripts/upstream.mjs --json           the same, as JSON
//   node scripts/upstream.mjs --report out.md  also write a Markdown report
//   node scripts/upstream.mjs --exit-changed   exit 1 when there are changes
//
// Set GITHUB_TOKEN to avoid the unauthenticated API's 60 requests an hour
// (GitHub Actions provides one). The pin is engine/UPSTREAM; update it after
// merging.
import { writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { readFile } from "node:fs/promises";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const args = process.argv.slice(2);
const asJson = args.includes("--json");
const exitChanged = args.includes("--exit-changed");
const reportAt = valueOf("--report");

function valueOf(flag) {
  const i = args.indexOf(flag);
  if (i < 0) return "";
  if (!args[i + 1] || args[i + 1].startsWith("-")) {
    console.error(`${flag} needs a file`);
    process.exit(2);
  }
  return args[i + 1];
}

function readPin(text) {
  const pin = {};
  for (const line of text.split("\n")) {
    const m = /^([a-z]+)=(.*)$/.exec(line.trim());
    if (m) pin[m[1]] = m[2].trim();
  }
  if (!/^[0-9a-f]{40}$/i.test(pin.commit || "")) {
    throw new Error("engine/UPSTREAM has no 40-character commit");
  }
  if (!/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(pin.repo || "")) {
    throw new Error("engine/UPSTREAM has no owner/repo");
  }
  return pin;
}

async function api(pathname) {
  const headers = {
    Accept: "application/vnd.github+json",
    "X-GitHub-Api-Version": "2022-11-28",
    "User-Agent": "agentferry-upstream-check",
  };
  if (process.env.GITHUB_TOKEN) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`;
  const res = await fetch(`https://api.github.com${pathname}`, { headers });
  if (!res.ok) {
    const body = await res.text().catch(() => "");
    throw new Error(`GitHub ${res.status} ${res.statusText} for ${pathname}: ${body.slice(0, 200)}`);
  }
  return res.json();
}

function oneLine(s) {
  return String(s || "").split("\n")[0].slice(0, 100);
}

function markdown(pin, repo, cmp) {
  const lines = [
    `# Upstream ${pin.repo} changes`,
    "",
    `Pinned at \`${pin.commit}\` (${pin.date}). Upstream is **${cmp.ahead_by} commit(s) ahead** on \`${repo.default_branch}\`.`,
    "",
  ];
  if (cmp.commits?.length) {
    lines.push("| Commit | Date | Author | Change |", "| --- | --- | --- | --- |");
    for (const c of cmp.commits) {
      const day = (c.commit?.author?.date || "").slice(0, 10);
      const who = c.author?.login || c.commit?.author?.name || "";
      lines.push(`| \`${c.sha.slice(0, 8)}\` | ${day} | ${who} | ${oneLine(c.commit?.message).replace(/\|/g, "\\|")} |`);
    }
    lines.push("");
  }
  if (cmp.files?.length) {
    lines.push(`Files touched: ${cmp.files.length}${cmp.files.length >= 300 ? " (list truncated by GitHub)" : ""}`, "");
    for (const f of cmp.files.slice(0, 40)) lines.push(`- \`${f.filename}\` (+${f.additions}/-${f.deletions})`);
    if (cmp.files.length > 40) lines.push(`- …and ${cmp.files.length - 40} more`);
    lines.push("");
  }
  lines.push(
    "Merge what matters, never blind-pull: this fork is rebranded, so upstream identifiers are mapped",
    "(`github.com/yetone/magpie` → `github.com/agentferry/agentferry/engine`, `Magpie` → `AgentFerry`,",
    "`magpie` → `agentferry`). After merging, update `engine/UPSTREAM` and run the engine tests.",
  );
  return lines.join("\n") + "\n";
}

const pin = readPin(await readFile(path.join(root, "engine", "UPSTREAM"), "utf8"));
const repo = await api(`/repos/${pin.repo}`);
const cmp = await api(`/repos/${pin.repo}/compare/${pin.commit}...${repo.default_branch}`);

const result = {
  repo: pin.repo,
  pinned: pin.commit,
  pinnedAt: pin.date,
  branch: repo.default_branch,
  ahead: cmp.ahead_by ?? 0,
  behind: cmp.behind_by ?? 0,
  status: cmp.status,
  commits: (cmp.commits || []).map((c) => ({
    sha: c.sha,
    date: c.commit?.author?.date || "",
    author: c.author?.login || c.commit?.author?.name || "",
    message: oneLine(c.commit?.message),
  })),
  files: (cmp.files || []).map((f) => ({ path: f.filename, additions: f.additions, deletions: f.deletions })),
};

if (reportAt) await writeFile(reportAt, markdown(pin, repo, cmp), "utf8");

if (asJson) {
  process.stdout.write(JSON.stringify(result, null, 2) + "\n");
} else {
  console.log(`${pin.repo}: pinned at ${pin.commit.slice(0, 8)} (${pin.date})`);
  if (!result.ahead) {
    console.log(`up to date with ${repo.default_branch}.`);
  } else {
    console.log(`${result.ahead} commit(s) ahead on ${repo.default_branch}:`);
    for (const c of result.commits) {
      console.log(`  ${c.sha.slice(0, 8)}  ${c.date.slice(0, 10)}  ${c.author.padEnd(18)} ${c.message}`);
    }
    if (cmp.commits?.length === 250) console.log("  (GitHub lists at most 250 commits per comparison)");
    if (result.files.length) {
      console.log(`  ${result.files.length} file(s) touched`);
      for (const f of result.files.slice(0, 20)) {
        console.log(`    ${f.path}  +${f.additions}/-${f.deletions}`);
      }
      if (result.files.length > 20) console.log(`    …and ${result.files.length - 20} more`);
    }
    if (reportAt) console.log(`report: ${reportAt}`);
  }
}

if (exitChanged && result.ahead > 0) process.exit(1);
