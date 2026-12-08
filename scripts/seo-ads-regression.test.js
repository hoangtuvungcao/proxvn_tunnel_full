"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const source = fs.readFileSync(path.join(__dirname, "../src/frontend/assets/js/site.js"), "utf8").replace(/\}\)\(\);\s*$/, "window.siteHelpers = { trackingAllowed: trackingAllowed, analyticsReferrer: analyticsReferrer, loadGA: loadGA, trackEvent: trackEvent }; })();");

function publicBrowser(options = {}) {
  const timers = [], scripts = [], calls = [];
  const node = () => ({
    textContent: "", setAttribute() {}, getAttribute() { return null; },
    addEventListener() {}, querySelector() { return null; }, querySelectorAll() { return []; },
    classList: { add() {}, remove() {}, toggle() {} }, appendChild() {}, style: {}
  });
  const config = options.inline === false ? null : { textContent: JSON.stringify(options.config || {}) };
  const document = {
    documentElement: { ...node(), lang: "en" }, body: node(), referrer: options.referrer || "",
    head: { appendChild(value) { scripts.push(value); } },
    querySelector(selector) { return selector === 'meta[name="robots"]' && options.noindex ? { content: "noindex, follow" } : null; },
    querySelectorAll() { return []; }, createElement: node, addEventListener() {},
    getElementById(id) { return id === "pv-site-config" ? config : null; }
  };
  const context = {
    document,
    navigator: { userAgent: "", language: "en", ...(options.navigator || {}) },
    location: { href: "https://example.com/docs/client?token=private#secret", origin: "https://example.com", pathname: "/docs/client" },
    localStorage: { getItem() { return null; }, setItem() {} },
    fetch(url) { calls.push(url); return Promise.resolve({ ok: false }); },
    setTimeout(callback) { timers.push(callback); return timers.length; }, clearTimeout() {},
    addEventListener() {}, matchMedia() { return { matches: false }; }, URL,
    ...options.globals
  };
  context.window = context;
  vm.runInContext(source, vm.createContext(context));
  return { context, scripts, timers, calls };
}

test("initial safe public configuration avoids another API roundtrip", async () => {
  const inline = publicBrowser();
  await new Promise(setImmediate);
  assert.deepEqual(inline.calls, []);
  const standalone = publicBrowser({ inline: false });
  await new Promise(setImmediate);
  assert.deepEqual(standalone.calls, ["/api/public/site"]);
});

test("privacy signals and error pages never boot analytics", async () => {
  for (const options of [
    { navigator: { doNotTrack: "1" } },
    { navigator: { globalPrivacyControl: true } },
    { globals: { doNotTrack: "1" } },
    { noindex: true }
  ]) {
    const env = publicBrowser({ ...options, config: { analytics_id: "G-ABC1234567" } });
    await new Promise(setImmediate);
    assert.equal(env.context.siteHelpers.trackingAllowed(), false);
    assert.equal(env.context.dataLayer, undefined);
    assert.deepEqual(env.scripts, []);
  }
});

test("analytics queues a clean page URL then waits until idle for its script", () => {
  const env = publicBrowser({ referrer: "https://source.example/articles?email=private@example.com#password" });
  env.context.siteHelpers.loadGA("G-ABC1234567");
  assert.deepEqual(env.scripts, []);
  const config = env.context.dataLayer[1][2];
  assert.equal(config.page_location, "https://example.com/docs/client");
  assert.equal(config.page_referrer, "https://source.example/");
  assert.equal(config.allow_google_signals, false);
  assert.equal(config.allow_ad_personalization_signals, false);
  assert.equal(config.cookie_domain, "example.com");
  assert.equal(config.cookie_expires, 31536000);
  assert.equal(config.cookie_flags, "SameSite=Lax;Secure");
  env.timers[0]();
  assert.equal(env.scripts.length, 1);
  assert.equal(env.scripts[0].src, "https://www.googletagmanager.com/gtag/js?id=G-ABC1234567");
  assert.doesNotMatch(JSON.stringify(Array.from(env.context.dataLayer, value => Array.from(value))), /private|secret|password/);
});

test("measurement hooks accept fixed event labels and discard free text", () => {
  const env = publicBrowser();
  env.context.siteHelpers.loadGA("G-ABC1234567");
  env.context.siteHelpers.trackEvent("install_click", "windows");
  env.context.siteHelpers.trackEvent("sponsor_click", "private@example.com");
  env.context.siteHelpers.trackEvent("private@example.com", "bad");
  const events = env.context.dataLayer.filter(value => value[0] === "event");
  assert.equal(events.length, 2);
  assert.equal(events[0][2].item, "windows");
  assert.equal(events[1][2].item, undefined);
});

test("ad blockers are never nagged with a blocking notice", () => {
  // The full-screen "please disable your ad blocker" wall hurt real users;
  // a blocked ad script must only leave the reserved slot empty.
  assert.doesNotMatch(source, /pv-ab-wall|detectAdblock|showAdblockNotice/);
});

test("WebMCP registers read-only docs search and status tools when modelContext exists", () => {
  const registered = [];
  const env = publicBrowser({
    globals: {
      navigator: {
        userAgent: "",
        language: "en",
        modelContext: {
          registerTool(tool) {
            registered.push(tool);
            return Promise.resolve();
          }
        }
      }
    }
  });
  assert.equal(registered.length, 2);
  assert.deepEqual(registered.map(t => t.name), ["search_proxvn_docs", "get_proxvn_status"]);
});
