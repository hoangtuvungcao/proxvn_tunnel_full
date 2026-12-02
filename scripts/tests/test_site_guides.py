"""Build both translations in isolation and check public guide navigation.

These checks catch a missing translated article, broken anchors, invalid JSON-LD
and known command mistakes without contacting production or running installers.
"""

from html.parser import HTMLParser
import importlib.util
import json
from pathlib import Path
import re
import sys
import tempfile
import unittest
from urllib.parse import unquote, urlsplit


SCRIPTS = Path(__file__).resolve().parents[1]


def public_artifact_risk(relative):
    """Classify accidental private artifacts by name without reading contents."""
    parts = Path(relative).parts
    if any(part.startswith(".") for part in parts):
        return "hidden path"
    private_directories = {"data", "backup", "backups", "logs", "secret", "secrets", "credentials", "__pycache__"}
    if any(part.lower() in private_directories for part in parts[:-1]):
        return "private directory"
    name = parts[-1].lower()
    if name in {"admin-password.txt", "id_rsa", "id_ed25519", "authorized_keys", "known_hosts"}:
        return "credential file"
    if re.search(r"(?:^|\.)env(?:\.|$)", name):
        return "environment file"
    private_suffixes = {".db", ".sqlite", ".sqlite3", ".sql", ".key", ".pem", ".p12", ".pfx", ".log", ".secret", ".bak", ".backup", ".old", ".orig", ".swp", ".dump"}
    if private_suffixes.intersection(Path(name).suffixes):
        return "database, key, log or backup file"
    if re.search(r"\.(?:db|sqlite3?)-(?:wal|shm|journal)(?:\.|$)", name) or name.endswith("~"):
        return "database sidecar or editor backup"
    return ""


class Page(HTMLParser):
    def __init__(self, source):
        super().__init__(convert_charrefs=True)
        self.lang = ""
        self.hrefs = []
        self.alternates = {}
        self.canonical = ""
        self.switch = ""
        self.ids = []
        self.h1 = 0
        self.h2 = 0
        self.code = []
        self.images = []
        self.stats = []
        self.policies = []
        self.paragraphs = []
        self._section = ""
        self._paragraph = None
        self._code_depth = 0
        self._code = []
        self._ld = None
        self.structured = []
        self.feed(source)

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "html":
            self.lang = attrs.get("lang")
        if attrs.get("id"):
            self.ids.append(attrs["id"])
        if tag == "h1":
            self.h1 += 1
        if tag == "h2":
            self.h2 += 1
            self._section = attrs.get("id", "")
        if tag == "p":
            self._paragraph = []
        if tag == "img":
            self.images.append(attrs)
        if "data-stat" in attrs:
            self.stats.append(attrs["data-stat"])
        if "data-policy" in attrs:
            self.policies.append(attrs["data-policy"])
        if tag == "a" and "href" in attrs:
            self.hrefs.append(attrs["href"])
            if "data-lang-switch" in attrs:
                self.switch = attrs["href"]
        if tag == "link":
            if attrs.get("rel") == "alternate":
                self.alternates[attrs.get("hreflang")] = attrs.get("href")
            if attrs.get("rel") == "canonical":
                self.canonical = attrs.get("href")
        if tag == "code":
            self._code_depth += 1
        if tag == "script" and attrs.get("type") == "application/ld+json":
            self._ld = []

    def handle_endtag(self, tag):
        if tag == "p" and self._paragraph is not None:
            self.paragraphs.append((self._section, " ".join(" ".join(self._paragraph).split())))
            self._paragraph = None
        if tag == "code":
            self._code_depth -= 1
            if self._code_depth == 0:
                self.code.append("".join(self._code))
                self._code = []
        if tag == "script" and self._ld is not None:
            self.structured.append(json.loads("".join(self._ld)))
            self._ld = None

    def handle_data(self, value):
        if self._paragraph is not None:
            self._paragraph.append(value)
        if self._code_depth:
            self._code.append(value)
        if self._ld is not None:
            self._ld.append(value)


class SiteGuideTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temporary = tempfile.TemporaryDirectory(prefix="proxvn-guide-tests-")
        cls.root = Path(cls.temporary.name)
        sys.path.insert(0, str(SCRIPTS))
        spec = importlib.util.spec_from_file_location("proxvn_guide_test_build", SCRIPTS / "build-site.py")
        cls.module = importlib.util.module_from_spec(spec)
        sys.modules[spec.name] = cls.module
        spec.loader.exec_module(cls.module)
        cls.original_root = cls.module.ROOT
        cls.module.ROOT = cls.root
        cls.module.build_all()
        cls.sources = {
            "/" + path.relative_to(cls.root).as_posix(): path.read_text(encoding="utf-8")
            for path in cls.root.rglob("*.html")
        }
        cls.pages = {path: Page(source) for path, source in cls.sources.items()}

    @classmethod
    def tearDownClass(cls):
        cls.module.ROOT = cls.original_root
        sys.modules.pop("proxvn_guide_test_build", None)
        sys.path.remove(str(SCRIPTS))
        cls.temporary.cleanup()

    def page_key(self, clean_path):
        if clean_path.endswith("/"):
            return clean_path + "index.html"
        if not Path(clean_path).suffix:
            return clean_path + ".html"
        return clean_path

    def assert_ddos_scope(self, text, language, path):
        """Keep the protection boundaries without fixing whole sentences."""
        text = " ".join(text.casefold().split())
        common = (r"\bddos\b", r"\b(?:cdn|cloudflare)\b", r"\btcp\b", r"\budp\b")
        localized = {
            "en": (r"\blimits?\b", r"\b(?:cannot|can't|does not|do not)\b", r"\b(?:network|internet|bandwidth)\b", r"\b(?:saturat\w*|fill\w*|overwhelm\w*)\b", r"\b(?:proxied|proxy|passes? through)\b", r"\bcontrol\b", r"\b(?:provider|upstream)\b"),
            "vi": (r"giới hạn", r"không", r"đường truyền|băng thông", r"nghẽn|đầy|quá tải", r"proxy|đi qua", r"điều khiển", r"nhà cung cấp|mạng phía trên"),
        }
        for pattern in common + localized[language]:
            self.assertRegex(text, pattern, f"missing DDoS scope {pattern!r} in {path}")

    def test_every_english_page_has_the_matching_vietnamese_page(self):
        english = {key for key in self.pages if not key.startswith("/vi/")}
        vietnamese = {key.removeprefix("/vi") for key in self.pages if key.startswith("/vi/")}
        self.assertEqual(english, vietnamese)
        for path, page in self.pages.items():
            expected = "vi" if path.startswith("/vi/") else "en"
            self.assertEqual(page.lang, expected, path)

    def test_guides_have_reciprocal_language_switches_and_localized_metadata(self):
        for slug in ("docs/client", "docs/self-host", "blog/run-client", "blog/self-host-server"):
            for language, prefix in (("en", ""), ("vi", "/vi")):
                path = prefix + "/" + slug
                with self.subTest(path=path):
                    page = self.pages[path + ".html"]
                    self.assertEqual(page.h1, 1)
                    self.assertEqual(len(page.ids), len(set(page.ids)), "duplicate anchor in " + path)
                    self.assertEqual(page.switch, ("" if language == "vi" else "/vi") + "/" + slug)
                    self.assertEqual(page.canonical, "https://__SITE_DOMAIN__" + path)
                    self.assertEqual(page.alternates["en"], "https://__SITE_DOMAIN__/" + slug)
                    self.assertEqual(page.alternates["vi"], "https://__SITE_DOMAIN__/vi/" + slug)
                    article = next(x for x in page.structured if x.get("@type") in ("TechArticle", "BlogPosting"))
                    self.assertEqual(article["inLanguage"], language)

    def test_public_internal_links_and_fragments_resolve(self):
        for path, page in self.pages.items():
            for href in page.hrefs:
                parsed = urlsplit(href)
                if parsed.scheme or parsed.netloc or not href.startswith(("/", "#")):
                    continue
                target = unquote(parsed.path) if parsed.path else path
                if target.startswith(("/assets/", "/bin/", "/api/", "/console", "/install")):
                    continue
                if target in ("/favicon.ico", "/favicon.svg", "/site.webmanifest"):
                    continue
                key = self.page_key(target)
                self.assertIn(key, self.pages, f"{path} links to missing page {href}")
                if parsed.fragment:
                    self.assertIn(unquote(parsed.fragment), self.pages[key].ids, f"{path} links to missing anchor {href}")

    def test_blog_lists_both_practical_guides_in_each_language(self):
        for prefix in ("", "/vi"):
            links = self.pages[prefix + "/blog/index.html"].hrefs
            for slug in ("run-client", "self-host-server"):
                self.assertIn(prefix + "/blog/" + slug, links)

    def test_command_reference_does_not_reintroduce_known_broken_examples(self):
        for prefix in ("", "/vi"):
            cli = self.pages[prefix + "/docs/cli.html"]
            commands = "\n".join(cli.code)
            self.assertNotIn("http web:80", commands)
            self.assertIn('"--host", "web"', commands)
            self.assertIn("systemctl daemon-reload", commands)
            share = "\n".join(self.pages[prefix + "/docs/file-sharing.html"].code)
            self.assertIn("sudo mkdir -p /mnt/proxvn", share)
            self.assertIn("/user:proxvn *", share)

    def test_handbooks_cover_more_than_the_quick_start(self):
        for prefix in ("", "/vi"):
            client = self.pages[prefix + "/docs/client.html"]
            server = self.pages[prefix + "/docs/self-host.html"]
            self.assertIn("config", client.ids)
            self.assertIn("background", client.ids)
            self.assertIn("client", server.ids)
            self.assertGreaterEqual(client.h2, 8)
            self.assertGreaterEqual(server.h2, 8)
            for slug in ("run-client", "self-host-server"):
                self.assertGreaterEqual(self.pages[prefix + "/blog/" + slug + ".html"].h2, 6)

    def test_documented_cli_flags_exist_in_current_client(self):
        source = (SCRIPTS.parent / "src/backend/cmd/client/main.go").read_text(encoding="utf-8")
        allowed = set(re.findall(r'flag\.(?:String|Bool|Int)\("([a-z][a-z-]*)"', source)) | {"help", "version"}
        for prefix in ("", "/vi"):
            page = self.pages[prefix + "/docs/client.html"]
            for block in page.code:
                for line in block.splitlines():
                    if not re.match(r"\s*(?:[\w.\"$/-]+/)?proxvn(?:\.exe)?\s", line):
                        continue
                    if not re.search(r"\b(?:http|tcp|udp|share)\b", line):
                        continue
                    flags = set(re.findall(r"--([a-z][a-z-]*)", line))
                    self.assertTrue(flags <= allowed, f"undocumented implementation flag {flags - allowed}: {line}")

    def test_glossary_has_localized_metadata_and_beginner_definitions(self):
        required = {"client", "server", "tunnel", "vps", "localhost", "port", "domain", "dns", "http-https", "tcp-udp", "console", "api-key", "certificate-pin", "checksum", "background", "need-server", "stay-online", "cost", "visitor-access", "first-check", "start"}
        for language, prefix in (("en", ""), ("vi", "/vi")):
            path = prefix + "/docs/glossary"
            with self.subTest(path=path):
                page = self.pages[path + ".html"]
                self.assertEqual(page.h1, 1)
                self.assertGreaterEqual(page.h2, 7)
                self.assertEqual(len(page.ids), len(set(page.ids)), "duplicate anchor in " + path)
                self.assertTrue(required <= set(page.ids), f"missing glossary definitions in {path}: {required - set(page.ids)}")
                self.assertEqual(page.switch, ("" if language == "vi" else "/vi") + "/docs/glossary")
                self.assertEqual(page.canonical, "https://__SITE_DOMAIN__" + path)
                self.assertEqual(page.alternates["en"], "https://__SITE_DOMAIN__/docs/glossary")
                self.assertEqual(page.alternates["vi"], "https://__SITE_DOMAIN__/vi/docs/glossary")
                article = next(x for x in page.structured if x.get("@type") == "TechArticle")
                self.assertEqual(article["inLanguage"], language)

    def test_new_guide_anchors_match_between_languages(self):
        for slug in ("docs/client", "docs/self-host", "docs/glossary", "blog/run-client", "blog/self-host-server", "download"):
            with self.subTest(slug=slug):
                self.assertEqual(self.pages["/" + slug + ".html"].ids, self.pages["/vi/" + slug + ".html"].ids)

    def test_public_home_and_console_guide_do_not_publish_telemetry_or_admin_screens(self):
        user_screens = {"console-mine.webp", "console-mobile.webp"}
        for prefix in ("", "/vi"):
            for suffix in ("/index.html", "/docs/console.html"):
                path = prefix + suffix
                with self.subTest(path=path):
                    page = self.pages[path]
                    self.assertEqual(page.stats, [], "public telemetry placeholder in " + path)
                    for image in page.images:
                        image_path = unquote(urlsplit(image.get("src", "")).path)
                        if "/assets/img/screens/" in image_path:
                            self.assertIn(Path(image_path).name, user_screens, f"admin screenshot in {path}: {image_path}")

    def test_home_displays_only_the_three_public_account_policy_fields(self):
        expected = ["tunnels_per_account", "reserved_names_per_account", "reserved_name_idle_days"]
        for prefix in ("", "/vi"):
            with self.subTest(prefix=prefix):
                self.assertCountEqual(self.pages[prefix + "/index.html"].policies, expected)

    def test_public_entry_pages_link_to_beginner_guides_and_glossary(self):
        for prefix in ("", "/vi"):
            for suffix in ("/index.html", "/download.html", "/docs/console.html"):
                path = prefix + suffix
                with self.subTest(path=path):
                    links = self.pages[path].hrefs
                    self.assertIn(prefix + "/docs/glossary", links)
                    beginner = "/docs/client" if suffix == "/docs/console.html" else "/blog/run-client"
                    self.assertIn(prefix + beginner, links)
            self.assertIn(prefix + "/blog/self-host-server", self.pages[prefix + "/index.html"].hrefs)

    def test_installation_pages_use_commands_instead_of_direct_binary_links(self):
        for prefix in ("", "/vi"):
            path = prefix + "/download.html"
            with self.subTest(path=path):
                page = self.pages[path]
                for href in page.hrefs:
                    target = unquote(urlsplit(href).path)
                    self.assertFalse(target.startswith(("/bin/", "/downloads/")), f"direct binary link on {path}: {href}")
                commands = "\n".join(page.code)
                self.assertIn("install.sh", commands)
                self.assertIn("install.ps1", commands)
                self.assertIn("install-server.sh", commands)

    def test_public_artifact_guard_catches_private_names_without_broad_substring_matches(self):
        unsafe = ("nested/.env.production", "proxvn.env", "dump.sql.gz", "proxvn.db-wal", "server.sqlite3-shm", "server.log.1.gz", "backup/site.tar.gz", "JWT.SECRET", "tls/server.key", "config.json.bak", "admin-password.txt")
        safe = ("install-server.sh", "install.sh", "install.ps1", "assets/js/console.js", "assets/js/keyboard.js", "assets/img/key-features.webp", "docs/secret-management.html", "blog/catalog.html", "site.webmanifest")
        for relative in unsafe:
            with self.subTest(relative=relative):
                self.assertTrue(public_artifact_risk(relative), "private artifact was allowed: " + relative)
        for relative in safe:
            with self.subTest(relative=relative):
                self.assertEqual(public_artifact_risk(relative), "", "public asset was blocked: " + relative)

    def test_public_artifact_inventory_contains_no_private_files_or_symlinks(self):
        public_root = SCRIPTS.parent / "src/frontend"
        self.assertTrue(public_root.is_dir())
        for path in sorted(public_root.rglob("*")):
            relative = path.relative_to(public_root)
            with self.subTest(path=relative.as_posix()):
                self.assertFalse(path.is_symlink(), "symlink in public artifact inventory: " + relative.as_posix())
                if path.is_file():
                    self.assertEqual(public_artifact_risk(relative), "", "private artifact in public root: " + relative.as_posix())

    def test_server_guides_explain_ddos_scope_at_the_network_setup_anchor(self):
        for language, prefix in (("en", ""), ("vi", "/vi")):
            for slug, anchor in (("docs/self-host", "ports"), ("blog/self-host-server", "firewall")):
                path = prefix + "/" + slug + ".html"
                with self.subTest(path=path, anchor=anchor):
                    page = self.pages[path]
                    self.assertIn(anchor, page.ids)
                    warnings = [text for section, text in page.paragraphs if section == anchor and re.search(r"\bddos\b", text, re.IGNORECASE)]
                    self.assertTrue(warnings, f"DDoS explanation missing under {path}#{anchor}")
                    self.assert_ddos_scope(" ".join(warnings), language, path + "#" + anchor)

    def test_home_faq_explains_ddos_scope_in_both_languages(self):
        for language, prefix in (("en", ""), ("vi", "/vi")):
            path = prefix + "/index.html"
            with self.subTest(path=path):
                faq = next(x for x in self.pages[path].structured if x.get("@type") == "FAQPage")
                questions = [item for item in faq["mainEntity"] if re.search(r"\bddos\b", item.get("name", ""), re.IGNORECASE)]
                self.assertEqual(len(questions), 1, "expected one DDoS FAQ entry in " + path)
                answer = questions[0].get("acceptedAnswer", {}).get("text", "")
                self.assert_ddos_scope(answer, language, path + " FAQ")

    def test_about_abuse_policy_does_not_guarantee_24h_handling_or_ip_bans(self):
        unsupported = (
            r"(?:^|[.!?]\s+)reports?\s+(?:are|will be)\s+(?:handled|resolved|processed)\s+within\s+24\s*(?:hours?|h)\b",
            r"(?:^|[.!?]\s+)chúng tôi\s+(?:sẽ\s+)?xử lý\s+trong vòng\s+24\s*giờ\b",
            r"\bthe tunnel is blocked and (?:the )?source ip (?:is )?banned\b",
            r"\btunnel vi phạm bị chặn và ip nguồn bị khóa\b",
        )
        ordinary_policy = (
            "We do not guarantee reports are handled within 24 hours. Administrators may block an abusive source IP after review.",
            "Please report abuse within 24 hours if possible.",
            "Chúng tôi không cam kết xử lý trong vòng 24 giờ. Quản trị viên có thể chặn IP sau khi xem xét.",
        )
        for text in ordinary_policy:
            for pattern in unsupported:
                self.assertNotRegex(text.casefold(), pattern, "guard rejects a conditional policy or reporting request")
        for prefix in ("", "/vi"):
            path = prefix + "/about.html"
            with self.subTest(path=path):
                page = self.pages[path]
                self.assertIn("abuse", page.ids)
                abuse = " ".join(text for section, text in page.paragraphs if section == "abuse").casefold()
                self.assertTrue(abuse, "missing abuse reporting instructions in " + path)
                for pattern in unsupported:
                    self.assertNotRegex(abuse, pattern, "unsupported abuse-handling promise in " + path)


if __name__ == "__main__":
    unittest.main()
