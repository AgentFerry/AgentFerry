import { chromium } from "playwright";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
page.on("console", (message) => {
  if (message.type() === "error") console.log("console error:", message.text());
});
page.on("pageerror", (error) => console.log("PAGEERROR:", error.message));
await page.goto("file://" + path.join(root, "ui", "demo.html"));
await page.waitForTimeout(900);
await page.click("[data-migrate]");
await page.waitForTimeout(700);
await page.screenshot({ path: path.join(root, "docs", "screenshot-modal.png") });
console.log("modal screenshot written");
await browser.close();
