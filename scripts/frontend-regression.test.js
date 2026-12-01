/* Run with: node --test scripts/frontend-regression.test.js
   These tests execute the shipped browser helpers in isolated browser stubs. */
"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");
const root = path.resolve(__dirname, "..");

function browser(overrides = {}) {
  const node = () => ({
    setAttribute() {}, getAttribute() { return null; }, addEventListener() {},
    querySelector() { return null; }, querySelectorAll() { return []; },
    appendChild() {}, remove() {}, focus() {}, style: {},
    classList: { add() {}, remove() {}, toggle() {} }
  });
  const document = {
    documentElement: { ...node(), lang: "en" }, body: node(), head: node(),
    getElementById: node, querySelector() { return null; }, querySelectorAll() { return []; },
    addEventListener() {}, createElement: node
  };
  const context = {
    document, navigator: { language: "en", userAgent: "", platform: "", maxTouchPoints: 0 },
    location: { href: "https://example.test/", origin: "https://example.test", hash: "", protocol: "https:", host: "example.test" },
    localStorage: { getItem() { return null; }, setItem() {}, removeItem() {} },
    fetch: async () => ({ ok: false, json: async () => ({}) }),
    addEventListener() {}, matchMedia() { return { matches: false }; },
    setTimeout, clearTimeout, setInterval, clearInterval, URL, AbortController, TextDecoder, Blob,
    ...overrides
  };
  context.window = context;
  return vm.createContext(context);
}

function source(relative) { return fs.readFileSync(path.join(root, relative), "utf8"); }

test("public configuration links reject executable protocols and credentials", () => {
  const context = browser();
  const code = source("src/frontend/assets/js/site.js").replace(/\}\)\(\);\s*$/, "window.helpers = { safeURL: safeURL }; })();");
  vm.runInContext(code, context);
  const safeURL = context.helpers.safeURL;
  for (const value of ["javascript:alert(1)", "java\nscript:alert(1)", "data:text/html,test", "file:///etc/passwd", "https://user:password@example.test", {}, null]) {
    assert.equal(safeURL(value), "", String(value));
  }
  assert.equal(safeURL("/docs/"), "https://example.test/docs/");
  assert.equal(safeURL("https://donate.example/path"), "https://donate.example/path");
});

function consoleBrowser(fetch) {
  const context = browser({ fetch });
  let code = source("src/frontend/assets/js/console.js");
  const startup = code.lastIndexOf('  api("GET", "/api/public/site")');
  assert.ok(startup > 0, "console startup marker exists");
  code = code.slice(0, startup) + "window.helpers = { api: api, pubLink: pubLink, validateNewPassword: validateNewPassword, pollLive: pollLive, getSnapshot: function() { return snapshot; }, setAdmin: function() { me = { role: 'admin' }; }, setVersion: function(v) { renderVersion = v; }, setToken: function(v) { token = v; } }; })();";
  vm.runInContext(code, context);
  return context;
}

test("console public URLs escape markup and reject executable schemes", () => {
  const context = consoleBrowser(async () => ({}));
  assert.doesNotMatch(context.helpers.pubLink({ protocol: "http", public: "javascript:alert(1)" }), /<a\b/);
  assert.doesNotMatch(context.helpers.pubLink({ protocol: "http", public: "https://user:password@example.test/" }), /<a\b/);
  const link = context.helpers.pubLink({ protocol: "http", public: 'https://example.test/?x="<img>' });
  assert.match(link, /<a\b/);
  assert.doesNotMatch(link, /<img>/);
  assert.match(link, /noopener noreferrer/);
});

test("console drops stale route responses before consumers run", async () => {
  let resolve;
  const context = consoleBrowser(() => new Promise(done => { resolve = done; }));
  const pending = context.helpers.api("GET", "/api/profile");
  context.helpers.setVersion(1);
  resolve({ ok: true, status: 200, json: async () => ({ username: "previous-route" }) });
  await assert.rejects(pending, error => error.message === "");
});

test("console drops responses from a previous session", async () => {
  let resolve;
  const context = consoleBrowser(() => new Promise(done => { resolve = done; }));
  context.helpers.setToken("old-token");
  const pending = context.helpers.api("GET", "/api/profile");
  context.helpers.setToken("new-token");
  resolve({ ok: true, status: 200, json: async () => ({ username: "old-session" }) });
  await assert.rejects(pending, error => error.message === "");
});

test("admin HTTP fallback retries immediately after a route invalidates its first response", async () => {
  const requests = [];
  const context = consoleBrowser(() => new Promise(resolve => { requests.push(resolve); }));
  context.location.hash = "#/system";
  context.helpers.setToken("qa-token");
  context.helpers.setAdmin();
  context.helpers.pollLive();
  assert.equal(requests.length, 2);
  context.helpers.setVersion(1);
  context.helpers.pollLive();
  assert.equal(requests.length, 2, "in-flight polling remains deduplicated");
  const response = value => ({ ok: true, status: 200, json: async () => value });
  requests[0](response({ old: true }));
  requests[1](response([]));
  await new Promise(setImmediate);
  assert.equal(requests.length, 4, "new route need not wait for the six-second timer");
  requests[2](response({ current: true }));
  requests[3](response([]));
  await new Promise(setImmediate);
  assert.equal(context.helpers.getSnapshot().overview.current, true);
});

test("new passwords use Unicode characters and bcrypt's 72-byte limit", () => {
  const context = consoleBrowser(async () => ({}));
  const valid = value => { const input = { value, setCustomValidity(message) { this.message = message; } }; const result = context.helpers.validateNewPassword(input); assert.equal(Boolean(input.message), !result); return result; };
  assert.equal(valid("😀".repeat(7)), false);
  assert.equal(valid("😀".repeat(8)), true);
  assert.equal(valid("😀".repeat(18)), true);
  assert.equal(valid("😀".repeat(19)), false);
  assert.equal(valid("a".repeat(72)), true);
  assert.equal(valid("a".repeat(73)), false);
});

test("file browser validates path segments without blocking ordinary dotted names", () => {
  const context = browser({ PV: { t: value => value, el() {}, icon() {}, toast() {}, store: { get() { return null; } } } });
  const code = source("src/backend/cmd/fileserver/static/browse.js");
  const wiring = code.indexOf("  // ------------------------------------------------------------ wiring");
  assert.ok(wiring > 0);
  vm.runInContext(code.slice(0, wiring) + "window.helpers = { validName: validName, pathFromHash: pathFromHash }; })();", context);
  for (const value of [".", "..", "a/b", "a\\b", "a\0b", "a\nb"]) assert.equal(Boolean(context.helpers.validName(value)), false, value);
  for (const value of ["notes..txt", ".env", "Ảnh gia đình"]) assert.equal(Boolean(context.helpers.validName(value)), true, value);
  for (const value of ["#/../", "#/%2e%2e/", "#/a%2fb/", "#/a%5cb/", "#/a%00b/"]) {
    context.location.hash = value;
    assert.equal(context.helpers.pathFromHash(), "/", value);
  }
  context.location.hash = "#/notes..txt/";
  assert.equal(context.helpers.pathFromHash(), "/notes..txt/");
});

test("editor text reads reject oversized metadata and oversized streams", async () => {
  const context = browser();
  vm.runInContext(source("src/backend/cmd/fileserver/static/common.js"), context);
  await assert.rejects(context.PV.readTextLimited({ headers: { get: () => "11" } }, 10), /too large/);
  let canceled = false;
  const body = { getReader: () => ({ read: async () => ({ done: false, value: new Uint8Array(11) }), cancel: async () => { canceled = true; } }) };
  await assert.rejects(context.PV.readTextLimited({ headers: { get: () => null }, body }, 10), /too large/);
  assert.equal(canceled, true);
});

test("editor text reads decode UTF-8 split across stream chunks", async () => {
  const context = browser();
  vm.runInContext(source("src/backend/cmd/fileserver/static/common.js"), context);
  const chunks = [new Uint8Array([0x41, 0xe1]), new Uint8Array([0xba, 0xa3])];
  const body = { getReader: () => ({ read: async () => chunks.length ? { done: false, value: chunks.shift() } : { done: true } }) };
  const result = await context.PV.readTextLimited({ headers: { get: () => null }, body }, 10);
  assert.equal(result, "Aả");
});

test("editor text reads cancel a stalled response body", async () => {
  let timeout, canceled = false;
  const context = browser({ setTimeout(callback) { timeout = callback; return 1; }, clearTimeout() {} });
  vm.runInContext(source("src/backend/cmd/fileserver/static/common.js"), context);
  const body = { getReader: () => ({ read: () => new Promise(() => {}), cancel: async () => { canceled = true; } }) };
  const pending = context.PV.readTextLimited({ headers: { get: () => null }, body }, 10);
  timeout();
  await assert.rejects(pending, /Connection error/);
  assert.equal(canceled, true);
});
