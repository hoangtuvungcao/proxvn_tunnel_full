"""Every docs page (EN and VI) must follow the same frame built by standardize_doc()."""
import re
import unittest
from pathlib import Path

FRONTEND = Path(__file__).resolve().parents[2] / "src/frontend"
PAGES = sorted([*FRONTEND.glob("docs/*.html"), *FRONTEND.glob("vi/docs/*.html")])


class DocsFrameTests(unittest.TestCase):
    def test_pages_exist_in_both_languages(self):
        english = {p.name for p in FRONTEND.glob("docs/*.html")}
        vietnamese = {p.name for p in FRONTEND.glob("vi/docs/*.html")}
        self.assertGreaterEqual(len(english), 14)
        self.assertEqual(english, vietnamese)

    def test_every_page_uses_the_standard_frame(self):
        for page in PAGES:
            with self.subTest(page=str(page.relative_to(FRONTEND))):
                html = page.read_text(encoding="utf-8")
                article = html[html.index('<article class="prose">'):html.index("</article>")]
                self.assertEqual(article.count("<h1"), 1)
                order = [article.index(marker) for marker in
                         ("<h1", '<p class="lead">', 'class="doc-summary"', 'class="doc-toc"', "<h2", "doc-help")]
                self.assertEqual(order, sorted(order), "frame parts are out of order")
                self.assertEqual(article.count("<dt>"), 3)
                headings = re.findall(r'<h2 id="([^"]+)"[^>]*>(\d+)\. ', article)
                self.assertGreaterEqual(len(headings), 2)
                self.assertEqual([int(n) for _, n in headings], list(range(1, len(headings) + 1)))
                toc = re.findall(r'<li><a href="#([^"]+)">', article[article.index('class="doc-toc"'):])
                self.assertEqual(toc[:len(headings)], [anchor for anchor, _ in headings])
                self.assertEqual(len(set(re.findall(r'\bid="([^"]+)"', html))),
                                 len(re.findall(r'\bid="([^"]+)"', html)), "duplicate id")


if __name__ == "__main__":
    unittest.main()
