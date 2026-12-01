"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const root = path.resolve(__dirname, "..");
const node = () => ({
  setAttribute() {}, getAttribute() { return null; }, addEventListener() {},
  querySelector() { return null; }, querySelectorAll() { return []; }, appendChild() {},
  remove() {}, focus() {}, style: {}, classList: { add() {}, remove() {}, toggle() {} }
});

function loadHelpers() {
  const document = {
    documentElement: { ...node(), lang: "en" }, body: node(), head: node(),
    getElementById: node, querySelector() { return null; }, querySelectorAll() { return []; },
    addEventListener() {}, createElement: node
  };
  const context = {
    document, navigator: { language: "en", userAgent: "", platform: "", maxTouchPoints: 0 },
    location: { href: "https://example.test/", origin: "https://example.test", hash: "", protocol: "https:", host: "example.test" },
    localStorage: { getItem() { return null; }, setItem() {}, removeItem() {} },
    fetch: async () => ({ ok: false, json: async () => ({}) }), addEventListener() {},
    matchMedia() { return { matches: false }; }, setTimeout, clearTimeout, setInterval, clearInterval,
    requestAnimationFrame() {}, cancelAnimationFrame() {}, URL, URLSearchParams, AbortController
  };
  context.window = context;
  const code = fs.readFileSync(path.join(root, "src/frontend/assets/js/console.js"), "utf8");
  const startup = code.lastIndexOf('  api("GET", "/api/public/site")');
  assert.ok(startup > 0, "console startup marker exists");
  vm.runInContext(code.slice(0, startup) + "window.helpers = { connectionErrors: connectionErrors }; })();", vm.createContext(context));
  return context.helpers;
}

const validate = loadHelpers().connectionErrors;
const valid = {
  tunnel_host: "tunnel.example.test", tunnel_port: 8882, public_host: "public.example.test",
  current_cert_pin: "a".repeat(64), next_cert_pin: "b".repeat(64)
};

test("connection form accepts DNS, IPv4, IPv6 and distinct SHA-256 pins", () => {
  assert.deepEqual(Array.from(validate(valid)), []);
  assert.deepEqual(Array.from(validate({ ...valid, tunnel_host: "203.0.113.8", public_host: "[2001:db8::8]" })), []);
});

test("connection form rejects endpoint schemes, paths, ports and invalid hosts", () => {
  for (const tunnel_host of ["", "https://edge.example.test", "edge.example.test:443", "edge.example.test/path", "999.1.2.3", "bad host"]) {
    assert.ok(validate({ ...valid, tunnel_host }).some(error => error.name === "tunnel_host"), tunnel_host);
  }
});

test("connection form enforces port bounds and numeric integer values", () => {
  for (const tunnel_port of [0, 65536, 443.5, NaN]) {
    assert.ok(validate({ ...valid, tunnel_port }).some(error => error.name === "tunnel_port"), String(tunnel_port));
  }
});

test("connection form accepts empty pins and rejects malformed or duplicate pins", () => {
  assert.deepEqual(Array.from(validate({ ...valid, current_cert_pin: "", next_cert_pin: "" })), []);
  assert.ok(validate({ ...valid, current_cert_pin: "bad" }).some(error => error.name === "current_cert_pin"));
  assert.ok(validate({ ...valid, next_cert_pin: "g".repeat(64) }).some(error => error.name === "next_cert_pin"));
  assert.ok(validate({ ...valid, next_cert_pin: valid.current_cert_pin }).some(error => error.name === "next_cert_pin"));
});
