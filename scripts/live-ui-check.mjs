import { chromium } from "playwright";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { Store } from "../dist/src/store.js";
import { scanAll } from "../dist/src/indexer.js";
import { startServer } from "../dist/src/server.js";
import { setupClaude, testCtx, tmpHome } from "../dist/test/helpers.js";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const home = await tmpHome("ferry-live-");
const ctx = testCtx(home);
await setupClaude(home, "Live UI session");
const scan = await scanAll(ctx, { agents: ["claude-code"] });
const store = new Store(ctx.config.dataDir);
await store.recordScan(scan.sessions, scan.statuses);
const running = await startServer({ ctx, store, port: 0, autoScan: false });

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
const errors = [];
page.on("console", (message) => {
  if (message.type() === "error") errors.push(message.text());
});
page.on("pageerror", (error) => errors.push(error.message));
await page.goto(running.url);
await page.waitForTimeout(1200);
const rows = await page.locator(".session-row").count();
console.log("rows:", rows);
await page.screenshot({ path: path.join(root, "docs", "screenshot-live-list.png") });

await page.locator(".session-row").first().click();
await page.waitForTimeout(700);
await page.locator("[data-migrate]").click();
await page.waitForTimeout(700);
const modalText = await page.locator(".modal").innerText();
console.log("modal has continuity:", /continuity/i.test(modalText), "targets:", await page.locator("[data-target]").count());
await page.screenshot({ path: path.join(root, "docs", "screenshot-live-modal.png") });

await page.locator("[data-confirm]").click();
await page.waitForTimeout(1200);
const successText = await page.locator(".success").innerText();
console.log("success:", /Ferried to Codex/i.test(successText), "resume:", /codex resume/.test(successText));
await page.screenshot({ path: path.join(root, "docs", "screenshot-live-success.png") });

console.log("console errors:", errors.length ? errors : "none");
await browser.close();
await running.close();
