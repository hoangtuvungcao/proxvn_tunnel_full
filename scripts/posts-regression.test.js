"use strict";
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

function loadHelpers() {
  const node = () => ({
    setAttribute() {}, getAttribute() { return null; }, addEventListener() {},
    querySelector() { return null; }, querySelectorAll() { return []; },
    appendChild() {}, remove() {}, focus() {}, style: {},
    classList: { add() {}, remove() {}, toggle() {} }
  });
  const context = {
    document: { documentElement: node(), body: node(), head: node(), getElementById: node, querySelector() { return null; }, addEventListener() {}, createElement: node },
    navigator: { language: "en" }, location: { hash: "", protocol: "https:", host: "example.test" },
    localStorage: { getItem() { return null; }, setItem() {}, removeItem() {} },
    fetch: async () => ({ ok: false, json: async () => ({}) }),
    addEventListener() {}, matchMedia() { return { matches: false }; },
    setTimeout, clearTimeout, setInterval, clearInterval, URL, URLSearchParams, AbortController, Blob
  };
  context.window = context;
  const code = fs.readFileSync(path.resolve(__dirname, "../src/frontend/assets/js/console.js"), "utf8");
  const startup = code.lastIndexOf('  api("GET", "/api/public/site")');
  assert.ok(startup > 0);
  vm.runInContext(code.slice(0, startup) + "window.helpers = { postErrors: postErrors, postSlug: postSlug, postValues: postValues, postPublicPath: postPublicPath, postPublicChecks: postPublicChecks }; })();", vm.createContext(context));
  return context.helpers;
}

const helpers = loadHelpers();
const valid = { title: "Public localhost safely", slug: "public-localhost-safely", description: "A useful description.", language: "en", author: "", content: "# Article\n\nUseful content.", format: "markdown", status: "draft" };

test("post editor accepts Markdown and imported HTML in both publication states", () => {
  for (const language of ["en", "vi"]) for (const format of ["markdown", "html"]) for (const status of ["draft", "published"]) {
    assert.deepEqual(Array.from(helpers.postErrors({ ...valid, language, format, status })), []);
  }
});

test("post validation names each field requiring a correction", () => {
  const values = { title: " ", description: "", content: "\n", slug: "Bad URL", author: "a".repeat(121), language: "fr", format: "text", status: "private" };
  const fields = helpers.postErrors(values).map(error => error.name);
  assert.deepEqual(Array.from(fields).sort(), ["author", "content", "description", "format", "language", "slug", "status", "title"].sort());
});

test("post text limits count Unicode characters and content limits count UTF-8 bytes", () => {
  assert.deepEqual(Array.from(helpers.postErrors({ ...valid, title: "😀".repeat(180), description: "ả".repeat(320), author: "Đ".repeat(120), content: "ả".repeat(87381) })), []);
  for (const [name, value] of [["title", "😀".repeat(181)], ["description", "ả".repeat(321)], ["author", "Đ".repeat(121)], ["content", "ả".repeat(87382)]]) {
    assert.ok(helpers.postErrors({ ...valid, [name]: value }).some(error => error.name === name), name);
  }
});

test("post URLs allow only canonical lowercase ASCII slug segments", () => {
  for (const slug of ["", "-title", "title-", "two--parts", "Mixed", "đường-dẫn", "../private", "a/b", "<img>", "a".repeat(121)]) {
    assert.ok(helpers.postErrors({ ...valid, slug }).some(error => error.name === "slug"), slug);
  }
  assert.equal(helpers.postSlug("Đường dẫn: Chia sẻ localhost & API!"), "duong-dan-chia-se-localhost-api");
  assert.equal(helpers.postSlug("x".repeat(119) + " — article"), "x".repeat(119));
  assert.equal(helpers.postPublicPath({ language: "vi", slug: valid.slug }), "/vi/blog/" + valid.slug);
  assert.equal(helpers.postPublicPath({ language: "en", slug: valid.slug }), "/blog/" + valid.slug);
  assert.equal(helpers.postPublicPath({ language: "en", slug: '"><img>' }), "/blog/%22%3E%3Cimg%3E");
});

test("saving trims metadata while preserving article source and explicit publication state", () => {
  const fields = Object.fromEntries(Object.entries(valid).map(([name, value]) => [name, { value: " " + value + " " }]));
  fields.language.value = "vi"; fields.format.value = "html";
  const result = helpers.postValues(fields, "draft");
  assert.equal(result.title, valid.title);
  assert.equal(result.slug, valid.slug);
  assert.equal(result.author, "");
  assert.equal(result.content, " " + valid.content + " ");
  assert.equal(result.status, "draft");
});

test("public resource shortcuts include both feeds and crawler reading resources", () => {
  const html = helpers.postPublicChecks();
  for (const resource of ["/rss.xml", "/vi/rss.xml", "/robots.txt", "/sitemap.xml", "/llms.txt"]) assert.ok(html.includes('href="' + resource + '"'), resource);
});
