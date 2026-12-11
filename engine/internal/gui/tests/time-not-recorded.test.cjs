// A session with no time used to render as thousands of years ago: Go's
// zero time is JSON "0001-01-01T00:00:00Z", which is a non-empty string, and
// Intl.RelativeTimeFormat turned it into "2,027年前".
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");

const app = fs.readFileSync(path.join(__dirname, "../assets/app.js"), "utf8");

function load() {
  const start = app.indexOf("function knownTime(");
  const end = app.indexOf("function stamp(");
  assert.ok(start > 0 && end > start, "knownTime and ago stay next to each other");
  const src = app.slice(start, end) + "\nreturn { knownTime, sessionWhen, shownWhen, ago };";
  return new Function("t", "intlLang", src)((s) => s, () => "zh-CN");
}

test("thinking and tool steps start open", () => {
  const src = fs.readFileSync(path.join(__dirname, "../assets/plugins/sessions/client.js"), "utf8");
  assert.match(src, /const stepsClosed/);
  assert.match(src, /d\.open = show/);
  assert.doesNotMatch(src, /stepsOpen/);
});

test("a zero Last never renders as thousands of years ago", () => {
  const { ago, shownWhen, sessionWhen, knownTime } = load();
  const zero = "0001-01-01T00:00:00Z";
  assert.equal(knownTime(zero), "");
  assert.equal(ago(zero), "Time not recorded");
  assert.equal(shownWhen({ last: zero }), "Time not recorded");
  assert.doesNotMatch(ago(zero), /2027|年前|years ago/);
  assert.equal(ago("not-a-date"), "Time not recorded");
  assert.equal(ago(""), "just now");
  const start = "2026-06-01T00:00:00Z";
  assert.equal(sessionWhen({ last: zero, start }), start);
  assert.equal(shownWhen({ last: zero, start }), ago(start));
  assert.match(ago(start), /ago|前|前/);
});
