// GitHub forces older action majors onto a newer Node runtime and prints a
// deprecation warning on every job. Keep the actions this repo uses on majors
// that run on the current runtime, and fail fast when a workflow pins an older
// one again. Dependabot keeps the majors current; this catches a downgrade or a
// copy-pasted old example before it reaches a runner.
import { readFile, readdir } from "node:fs/promises";
import path from "node:path";

// The first major of each action that targets Node 24. Raise these when a new
// major moves to the next runtime.
const MINIMUM = new Map([
  ["actions/checkout", 7],
  ["actions/setup-node", 7],
  ["actions/setup-go", 7],
  ["actions/upload-artifact", 7],
  ["actions/download-artifact", 8],
  ["docker/setup-qemu-action", 4],
  ["docker/setup-buildx-action", 4],
  ["docker/login-action", 4],
  ["docker/build-push-action", 7],
  ["softprops/action-gh-release", 3],
]);

const ROOTS = [".github/workflows", ".github/actions"];

async function* yamlFiles(dir) {
  let entries;
  try {
    entries = await readdir(dir, { withFileTypes: true });
  } catch {
    return;
  }
  for (const entry of entries) {
    const file = path.join(dir, entry.name);
    if (entry.isDirectory()) yield* yamlFiles(file);
    else if (/\.ya?ml$/i.test(entry.name)) yield file;
  }
}

function versionMajor(ref) {
  if (/^[0-9a-f]{40}$/i.test(ref)) return null; // a pinned SHA: not comparable
  const match = /^v?(\d+)(?:\.|$)/.exec(ref);
  return match ? Number(match[1]) : null;
}

const problems = [];
let checked = 0;

for (const root of ROOTS) {
  for await (const file of yamlFiles(root)) {
    const lines = (await readFile(file, "utf8")).split("\n");
    for (const [index, line] of lines.entries()) {
      if (line.trimStart().startsWith("#")) continue;
      const uses = /\buses:\s*([A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+(?:\/[A-Za-z0-9_.-]+)?)@([^\s#]+)/.exec(line);
      if (!uses) continue;
      const [, action, ref] = uses;
      const minimum = MINIMUM.get(action);
      if (minimum === undefined) continue;
      checked++;
      const major = versionMajor(ref);
      if (major !== null && major < minimum) {
        problems.push(
          `${file}:${index + 1} uses ${action}@${ref}; use v${minimum} or newer so it runs on the current Node runtime`,
        );
      }
    }
  }
}

if (problems.length) {
  console.error(problems.join("\n"));
  process.exit(1);
}
console.log(`action runtimes: ${checked} references checked, all current`);
