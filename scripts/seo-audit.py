#!/usr/bin/env python3
"""Offline SEO preflight for generated ProxVN HTML and its keyword map.

This tool reads local files only. It does not make HTTP requests, simulate visits,
or send data to search engines. Use Search Console/Bing Webmaster for live data.
"""
import argparse
import html
import json
import pathlib
import re
import sys
import unicodedata
from collections import defaultdict
from html.parser import HTMLParser


class PageParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.title = []
        self.description = ""
        self.robots = ""
        self.canonical = ""
        self.language = ""
        self.h1s = []
        self.hreflangs = set()
        self.jsonld = []
        self.visible_text = []
        self._in_title = False
        self._in_h1 = False
        self._in_jsonld = False
        self._suppressed = 0
        self._current_h1 = []
        self._current_jsonld = []

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "html":
            self.language = attrs.get("lang", "")
        elif tag == "title":
            self._in_title = True
        elif tag == "h1":
            self._in_h1 = True
            self._current_h1 = []
        elif tag in {"script", "style", "noscript"}:
            self._suppressed += 1
            if tag == "script" and attrs.get("type", "").lower() == "application/ld+json":
                self._in_jsonld = True
                self._current_jsonld = []
        elif tag == "meta":
            name = attrs.get("name", "").lower()
            if name == "description":
                self.description = attrs.get("content", "")
            elif name == "robots":
                self.robots = attrs.get("content", "")
        elif tag == "link":
            rel = {part.lower() for part in attrs.get("rel", "").split()}
            if "canonical" in rel:
                self.canonical = attrs.get("href", "")
            if "alternate" in rel and attrs.get("hreflang"):
                self.hreflangs.add(attrs["hreflang"].lower())

    def handle_endtag(self, tag):
        if tag == "title":
            self._in_title = False
        elif tag == "h1" and self._in_h1:
            self.h1s.append(" ".join("".join(self._current_h1).split()))
            self._in_h1 = False
        elif tag in {"script", "style", "noscript"} and self._suppressed:
            if tag == "script" and self._in_jsonld:
                self.jsonld.append("".join(self._current_jsonld))
                self._in_jsonld = False
            self._suppressed -= 1

    def handle_data(self, data):
        if self._in_title:
            self.title.append(data)
        if self._in_h1:
            self._current_h1.append(data)
        if self._in_jsonld:
            self._current_jsonld.append(data)
        if not self._suppressed:
            self.visible_text.append(data)


def normalize(value):
    value = html.unescape(value).casefold()
    value = unicodedata.normalize("NFD", value)
    value = "".join(char for char in value if unicodedata.category(char) != "Mn")
    return " ".join(re.sub(r"[^\w]+", " ", value, flags=re.UNICODE).split())


def file_for_route(root, route):
    clean = route.split("?", 1)[0].split("#", 1)[0]
    if not clean.startswith("/") or clean.startswith("//"):
        raise ValueError(f"route must be an absolute same-site path: {route}")
    relative = clean.lstrip("/")
    if not relative or relative.endswith("/"):
        relative += "index.html"
    elif not pathlib.PurePosixPath(relative).suffix:
        relative += ".html"
    candidate = (root / pathlib.PurePosixPath(relative)).resolve()
    if root.resolve() not in candidate.parents and candidate != root.resolve():
        raise ValueError(f"route escapes frontend root: {route}")
    return candidate


def parse_page(path):
    parser = PageParser()
    parser.feed(path.read_text(encoding="utf-8"))
    parser.close()
    return {
        "title": " ".join("".join(parser.title).split()),
        "description": " ".join(parser.description.split()),
        "robots": parser.robots,
        "canonical": parser.canonical,
        "language": parser.language.lower(),
        "h1s": parser.h1s,
        "hreflangs": parser.hreflangs,
        "jsonld": parser.jsonld,
        "text": " ".join(" ".join(parser.visible_text).split()),
    }


def main():
    cli = argparse.ArgumentParser(description="Audit generated site SEO metadata locally; no network traffic is sent.")
    cli.add_argument("--root", type=pathlib.Path, default=pathlib.Path("src/frontend"), help="generated frontend root")
    cli.add_argument("--keywords", type=pathlib.Path, default=pathlib.Path("config/seo-keywords.json"), help="keyword-to-page map")
    cli.add_argument("--strict", action="store_true", help="exit nonzero for warnings as well as errors")
    args = cli.parse_args()

    root = args.root.resolve()
    if not root.is_dir():
        cli.error(f"frontend root is not a directory: {root}")
    try:
        keyword_map = json.loads(args.keywords.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        cli.error(f"cannot read keyword map {args.keywords}: {exc}")
    if keyword_map.get("version") != 1 or not isinstance(keyword_map.get("pages"), list):
        cli.error("keyword map must have version 1 and a pages array")

    totals = {"error": 0, "warning": 0, "pass": 0}
    issues = []
    pages = keyword_map["pages"]
    titles = defaultdict(list)
    canonicals = defaultdict(list)
    primary_by_language = defaultdict(list)

    for entry in pages:
        route = entry.get("path", "")
        label = route or "(missing path)"
        page_issues = []
        try:
            path = file_for_route(root, route)
            if not path.is_file():
                page_issues.append(("error", f"mapped file not found: {path.relative_to(root)}"))
                page = None
            else:
                page = parse_page(path)
        except (ValueError, OSError) as exc:
            page_issues.append(("error", str(exc)))
            page = None

        if page:
            if not page["title"]:
                page_issues.append(("error", "missing title"))
            elif not 15 <= len(page["title"]) <= 70:
                page_issues.append(("warning", f"title is {len(page['title'])} characters; review SERP fit"))
            if not page["description"]:
                page_issues.append(("error", "missing meta description"))
            elif len(page["description"]) > 320:
                page_issues.append(("warning", f"meta description is {len(page['description'])} characters"))
            if not page["canonical"]:
                page_issues.append(("error", "missing canonical URL"))
            else:
                canonicals[page["canonical"]].append(label)
                if not page["canonical"].startswith("https://"):
                    page_issues.append(("warning", "canonical is not HTTPS"))
                canonical_path = re.sub(r"^https?://[^/]+", "", page["canonical"])
                expected_path = route if route != "/" else "/"
                if canonical_path.rstrip("/") != expected_path.rstrip("/"):
                    page_issues.append(("warning", f"canonical path {canonical_path!r} does not match mapped route"))
            if entry.get("language") and page["language"] != entry["language"].lower():
                page_issues.append(("error", f"lang={page['language']!r}, expected {entry['language']!r}"))
            if "noindex" in page["robots"].lower():
                page_issues.append(("error", "keyword-mapped page is marked noindex"))
            if len(page["h1s"]) != 1:
                page_issues.append(("warning", f"expected one H1; found {len(page['h1s'])}"))
            missing_alts = {"en", "vi", "x-default"} - page["hreflangs"]
            if missing_alts:
                page_issues.append(("warning", "missing hreflang: " + ", ".join(sorted(missing_alts))))
            for raw_jsonld in page["jsonld"]:
                try:
                    json.loads(raw_jsonld)
                except json.JSONDecodeError as exc:
                    page_issues.append(("error", f"invalid JSON-LD: {exc.msg}"))
            primary = entry.get("primary", "")
            if primary:
                primary_by_language[entry.get("language", "")].append((normalize(primary), route))
                corpus = normalize(" ".join([page["title"], *page["h1s"], page["text"]]))
                topic_words = {word for word in normalize(primary).split() if len(word) >= 3}
                present_words = topic_words.intersection(corpus.split())
                coverage = len(present_words) / len(topic_words) if topic_words else 1
                if coverage < 0.6:
                    page_issues.append(("warning", f"only {len(present_words)}/{len(topic_words)} primary-topic words found; review page intent: {primary!r}"))
                else:
                    page_issues.append(("pass", f"primary-topic word coverage {len(present_words)}/{len(topic_words)} (editorial check only)"))
            if page["title"]:
                titles[normalize(page["title"])].append(label)

        if not page_issues:
            page_issues.append(("pass", "basic metadata present"))
        for severity, message in page_issues:
            totals[severity] += 1
            issues.append((severity, label, message))

    for title, routes in titles.items():
        if title and len(routes) > 1:
            totals["warning"] += 1
            issues.append(("warning", ", ".join(routes), "duplicate page title"))
    for canonical, routes in canonicals.items():
        if canonical and len(routes) > 1:
            totals["error"] += 1
            issues.append(("error", ", ".join(routes), "duplicate canonical URL"))
    for language, mappings in primary_by_language.items():
        seen = {}
        for phrase, route in mappings:
            if phrase in seen:
                totals["warning"] += 1
                issues.append(("warning", f"{seen[phrase]}, {route}", f"duplicate primary phrase for {language}"))
            seen[phrase] = route

    print(f"Offline SEO preflight: {len(pages)} mapped pages under {root}")
    print("No network requests are made. A clean audit does not imply indexing or rankings.")
    for severity, route, message in issues:
        print(f"{severity.upper():7} {route}: {message}")
    print(f"Summary: {totals['pass']} pass, {totals['warning']} warning, {totals['error']} error")
    return 1 if totals["error"] or (args.strict and totals["warning"]) else 0


if __name__ == "__main__":
    sys.exit(main())
