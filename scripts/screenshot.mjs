import { chromium } from "playwright";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const target = path.resolve(process.argv[2] || path.join(root, "ui", "demo-list.html"));
const output = path.resolve(process.argv[3] || path.join(root, "docs", "screenshot.png"));
const width = Number(process.argv[4] || 1440);
const height = Number(process.argv[5] || 1000);

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width, height }, deviceScaleFactor: 1 });
page.on("console", (message) => console.log("console:", message.type(), message.text()));
page.on("pageerror", (error) => console.log("PAGEERROR:", error.message));
await page.goto("file://" + target);
await page.waitForTimeout(1400);
const info = await page.evaluate(() => {
  const rect = (selector) => {
    const el = document.querySelector(selector);
    return el ? el.getBoundingClientRect().toJSON() : null;
  };
  return {
    rows: document.querySelectorAll(".session-row").length,
    sessions: document.querySelectorAll(".session-row").length,
    rail: rect(".rail"),
    main: rect(".main"),
    hero: rect(".hero"),
    list: rect("#session-list"),
    detail: rect("#detail"),
    view: rect("#view-library"),
    bodyText: document.body.innerText.slice(0, 240),
    modal: document.querySelector("#modal-root").innerHTML.slice(0, 80),
  };
});
console.log(JSON.stringify(info, null, 2));
await page.screenshot({ path: output, fullPage: false });
console.log("screenshot:", output);
await browser.close();
