package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestBlogChromePreservesExistingControlsAndFooter(t *testing.T) {
	st := newTestStaticSite(t)
	for _, language := range []string{"en", "vi"} {
		t.Run(language, func(t *testing.T) {
			rel, other, alternate := "blog/index.html", "vi", "/vi/blog/guide"
			if language == "vi" {
				rel, other, alternate = "vi/blog/index.html", "en", "/blog/guide"
			}
			source := `<!doctype html><html><head><title>Blog</title></head><body><a class="skip" href="#main">Skip</a><div class="announce">Announcement</div><header class="compact site-header sticky"><div class="nav"><a class="brand" href="https://__SITE_DOMAIN__/">ProxVN</a><a href="/docs/">Docs</a><a class="lang-btn" href="/old" hreflang="` + other + `" data-lang-switch>Language</a><button data-theme-toggle aria-label="Theme"><svg><use href="/assets/img/icons.svg#moon"></use></svg></button><button data-menu aria-expanded="false">Menu</button></div><nav class="mobile-nav"><a href="/old-mobile" hreflang="` + other + `">Mobile language</a><a href="/same-language" hreflang="` + language + `">Same language</a><a data-lang-switch>Switch without href</a></nav></header><main><h1>Old article heading</h1></main><footer class="site-footer padded"><a href="/privacy">Privacy</a><a href="/terms">Terms</a><a href="mailto:hello@__SITE_DOMAIN__">Contact</a><span data-year>__YEAR__</span></footer><script src="/assets/js/site.js"></script></body></html>`
			writeStaticFixture(t, st, rel, source)
			header, footer, ok := st.blogChrome(language, alternate)
			if !ok {
				t.Fatal("existing site chrome was not found")
			}
			for _, required := range []string{`class="compact site-header sticky"`, `href="https://example.com/"`, `href="/docs/"`, `data-theme-toggle`, `icons.svg#moon`, `data-menu`, `aria-expanded="false"`, `class="mobile-nav"`, `href="/same-language"`} {
				if !strings.Contains(header, required) {
					t.Fatalf("header lost %q: %s", required, header)
				}
			}
			doc, err := html.Parse(strings.NewReader(header))
			if err != nil {
				t.Fatal(err)
			}
			var destinations []string
			var collect func(*html.Node)
			collect = func(node *html.Node) {
				if node.Type == html.ElementNode && node.Data == "a" && nodeAttr(node, "href") == alternate {
					destinations = append(destinations, alternate)
				}
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					collect(child)
				}
			}
			collect(doc)
			if len(destinations) != 3 || strings.Contains(header, `href="/old`) {
				t.Fatalf("desktop/mobile switches did not point to %s: %s", alternate, header)
			}
			for _, required := range []string{`class="site-footer padded"`, `href="/privacy"`, `href="/terms"`, `href="mailto:hello@example.com"`, `data-year`} {
				if !strings.Contains(footer, required) {
					t.Fatalf("footer lost %q: %s", required, footer)
				}
			}
			for _, forbidden := range []string{"__SITE_DOMAIN__", "__YEAR__", "Old article heading", "Announcement", `class="skip"`, `<script`} {
				if strings.Contains(header+footer, forbidden) {
					t.Fatalf("chrome included %q: %s %s", forbidden, header, footer)
				}
			}
			unchanged, err := os.ReadFile(filepath.Join(st.root, filepath.FromSlash(rel)))
			if err != nil || string(unchanged) != source {
				t.Fatalf("source template was modified: %v", err)
			}
		})
	}
}

func TestBlogChromeRequiresBothPublicChromeNodes(t *testing.T) {
	for _, fixture := range []string{"", `<header class="site-header">Header</header>`, `<footer class="site-footer">Footer</footer>`, `<header>Other header</header><footer>Other footer</footer>`, `<div class="site-header">Not a header</div><div class="site-footer">Not a footer</div>`} {
		t.Run(fixture, func(t *testing.T) {
			st := newTestStaticSite(t)
			if fixture != "" {
				writeStaticFixture(t, st, "blog/index.html", fixture)
			}
			header, footer, ok := st.blogChrome("en", "/vi/blog/")
			if ok || header != "" || footer != "" {
				t.Fatalf("partial template did not use fallback: %q %q %v", header, footer, ok)
			}
		})
	}
}

func TestBlogChromeCannotFollowTemplateSymlinkOutsideRoot(t *testing.T) {
	st := newTestStaticSite(t)
	outside := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(outside, []byte(`<header class="site-header">Private</header><footer class="site-footer">Private</footer>`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(st.root, "blog"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(st.root, "blog", "index.html")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if header, footer, ok := st.blogChrome("en", "/vi/blog/"); ok || header != "" || footer != "" {
		t.Fatalf("out-of-root template was read: %q %q", header, footer)
	}
}
