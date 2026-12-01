import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const ui = path.join(root, "ui");
const [html, styles, extras, demo, app] = await Promise.all([
  readFile(path.join(ui, "index.html"), "utf8"),
  readFile(path.join(ui, "styles.css"), "utf8"),
  readFile(path.join(ui, "extras.css"), "utf8"),
  readFile(path.join(ui, "demo-data.js"), "utf8"),
  readFile(path.join(ui, "app.js"), "utf8"),
]);

const safe = (js) => js.replace(/<\/script>/gi, "<\\/script>");

const out = html
  .replace(
    '<link rel="stylesheet" href="styles.css" />\n    <link rel="stylesheet" href="extras.css" />',
    () => `<style>\n${styles}\n${extras}\n</style>`,
  )
  .replace('<link rel="icon" href="favicon.svg" type="image/svg+xml" />', () => "")
  .replace(
    '<script src="app.js" defer></script>',
    () => `<script>\n${safe(demo)}\n</script>\n    <script>\n${safe(app)}\n</script>`,
  );

await writeFile(path.join(ui, "demo.html"), out);
await writeFile(
  path.join(ui, "demo-list.html"),
  out.replace(
    "window.__FERRY_DEMO__ = true;",
    "window.__FERRY_DEMO__ = true; window.__FERRY_DEMO_LIST__ = true;",
  ),
);
console.log(`wrote ${path.join(ui, "demo.html")} (${(out.length / 1024).toFixed(0)} KB)`);
console.log(`wrote ${path.join(ui, "demo-list.html")}`);
