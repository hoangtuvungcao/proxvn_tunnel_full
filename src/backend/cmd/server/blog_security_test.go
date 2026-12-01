package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"proxvn/backend/internal/database"
)

func TestBlogSanitizerRemovesActiveHTMLAndUnsafeDestinations(t *testing.T) {
	for _, source := range []string{
		`<h2 onclick="alert(1)" style="position:fixed">Safe heading</h2><script>alert(1)</script><iframe src="https://evil.test"></iframe>`,
		`<a href="javascript:alert(1)">Safe heading</a><img src="data:image/svg+xml,x" onerror="alert(1)">`,
		`<a href="java&#x09;script:alert(1)">Safe heading</a><a href="//evil.test">link</a><img src="mailto:private@example.test">`,
		`<form action="/api/admin/posts"><input value="private"></form><svg><a xlink:href="javascript:alert(1)">bad</a></svg><p>Safe heading</p>`,
		`<math><mtext><table><mglyph><style><!--</style><img title="--><img src=x onerror=alert(1)>"></table></mtext></math><p>Safe heading</p>`,
	} {
		clean, err := renderBlogContent(database.BlogPost{Content: source, Format: "html"})
		if err != nil || !strings.Contains(clean, "Safe heading") {
			t.Fatalf("lost safe content: %q, %v", clean, err)
		}
		for _, unsafe := range []string{"<script", "<iframe", "<form", "<input", "<svg", "<math", "<style", "onclick=", "onerror=", "javascript:", "data:image", `src="mailto:`, `href="//`, "style="} {
			if strings.Contains(strings.ToLower(clean), unsafe) {
				t.Fatalf("unsafe HTML %q survived sanitization: %s", unsafe, clean)
			}
		}
	}
	clean, err := renderBlogContent(database.BlogPost{Format: "markdown", Content: "## Guide\n\n[Docs](/docs/) and [Contact](mailto:help@example.test)\n\n```sh\nproxvn http 3000\n```\n\n<script>alert(1)</script>"})
	if err != nil || !strings.Contains(clean, `<h2>Guide</h2>`) || !strings.Contains(clean, `href="/docs/"`) || !strings.Contains(clean, `href="mailto:help@example.test"`) || !strings.Contains(clean, "proxvn http 3000") || strings.Contains(clean, "<script") {
		t.Fatalf("Markdown rendering lost safe structure or kept script: %s, %v", clean, err)
	}
}

func TestManagedBlogDraftsAndDeletionsCannotLeakThroughBundledCopies(t *testing.T) {
	st := newTestStaticSite(t)
	st.s.db = newConnectionTestDB(t)
	writeStaticFixture(t, st, "404.html", `<html><head><meta name="robots" content="noindex"></head><body><h1>Not found</h1></body></html>`)
	for _, slug := range []string{"hidden-draft", "hidden-deleted", "public-article"} {
		writeStaticFixture(t, st, "blog/"+slug+".html", `<html><head><title>Old bundled copy</title></head><body><article><h1>`+slug+`</h1><p>bundled-secret-marker</p></article></body></html>`)
	}
	writeStaticFixture(t, st, "blog/index.html", `<html><head></head><body><main>bundled-secret-marker</main></body></html>`)
	draft := database.BlogPost{Language: "en", Slug: "hidden-draft", Title: "Private draft title", Description: "draft-secret-marker", Content: "draft-secret-marker", Status: "draft"}
	deleted := database.BlogPost{Language: "en", Slug: "hidden-deleted", Title: "Deleted article title", Description: "deleted-secret-marker", Content: "deleted-secret-marker", Status: "published"}
	public := database.BlogPost{Language: "en", Slug: "public-article", Title: "Published article", Description: "Public summary", Content: "## Public content", Status: "published"}
	for _, post := range []*database.BlogPost{&draft, &deleted, &public} {
		if err := st.s.db.CreateBlogPost(post); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.s.db.DeleteBlogPost(deleted.ID); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{draft.Slug, deleted.Slug} {
		for _, suffix := range []string{"", "/", ".html", ".md"} {
			path := "/blog/" + slug + suffix
			w := serveStatic(st, http.MethodGet, path)
			if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "secret-marker") || !strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") {
				t.Fatalf("private article %s: status=%d headers=%v body=%s", path, w.Code, w.Header(), w.Body)
			}
			if head := serveStatic(st, http.MethodHead, path); head.Code != http.StatusNotFound || head.Body.Len() != 0 {
				t.Fatalf("private HEAD %s: status=%d body=%s", path, head.Code, head.Body)
			}
		}
	}
	for _, path := range []string{"/blog/", "/blog/index.md", "/rss.xml", "/llms.txt", "/sitemap.xml"} {
		w := serveStatic(st, http.MethodGet, path)
		if w.Code != http.StatusOK {
			t.Fatalf("public discovery %s: status=%d body=%s", path, w.Code, w.Body)
		}
		for _, private := range []string{"hidden-draft", "hidden-deleted", "secret-marker"} {
			if strings.Contains(w.Body.String(), private) {
				t.Fatalf("discovery %s leaked %q: %s", path, private, w.Body)
			}
		}
	}
	w := serveStatic(st, http.MethodGet, "/blog/public-article")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Public content") || strings.Contains(w.Body.String(), "bundled-secret-marker") {
		t.Fatalf("published renderer: status=%d body=%s", w.Code, w.Body)
	}
	etag := w.Header().Get("ETag")
	public.Status = "draft"
	if err := st.s.db.UpdateBlogPost(&public); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/blog/public-article", nil)
	req.Header.Set("If-None-Match", etag)
	w = httptest.NewRecorder()
	st.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "Public content") {
		t.Fatalf("conditional request reused unpublished page: status=%d body=%s", w.Code, w.Body)
	}
}
