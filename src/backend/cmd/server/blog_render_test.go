package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"proxvn/backend/internal/database"
)

func TestBlogRendererSanitizesHTMLAndMarkdown(t *testing.T) {
	for _, tt := range []struct{ format, content string }{
		{"html", `<h2 id="steps" onclick="bad()">Steps</h2><p>Hello <strong>world</strong></p><script>alert(1)</script><style>body{display:none}</style><iframe src="https://evil.test"></iframe><a href="jav&#x61;script:alert(2)" onclick="x()">bad</a><img src="data:image/svg+xml,bad" onerror="x()"><a href="//evil.test">relative host</a><svg><a href="javascript:bad()">svg</a></svg><a href="/docs/client#start">Guide</a><pre><code>proxvn http 3000</code></pre>`},
		{"markdown", "## Steps\n\nHello **world**\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(2))\n\n[Guide](/docs/client#start)\n\n```sh\nproxvn http 3000\n```"},
	} {
		t.Run(tt.format, func(t *testing.T) {
			result, err := renderBlogContent(database.BlogPost{Format: tt.format, Content: tt.content})
			if err != nil {
				t.Fatal(err)
			}
			for _, unsafe := range []string{"<script", "<style", "<iframe", "<svg", "javascript:", "onclick=", "onerror=", "data:image", `href="//`} {
				if strings.Contains(result, unsafe) {
					t.Fatalf("unsafe %q in %s", unsafe, result)
				}
			}
			for _, safe := range []string{"Steps", "<strong>world</strong>", `/docs/client#start`, "proxvn http 3000"} {
				if !strings.Contains(result, safe) {
					t.Fatalf("missing %q in %s", safe, result)
				}
			}
		})
	}
}

func TestBlogImportPreservesEditsAndNeverResurrectsDeletedArticles(t *testing.T) {
	st := newTestStaticSite(t)
	file := filepath.Join(t.TempDir(), "blog.db")
	db, err := database.NewDatabase(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st.s.db = db
	writeStaticFixture(t, st, "blog/welcome.html", `<html><head><meta name="description" content="A guide"><script type="application/ld+json">{"@type":"BlogPosting","datePublished":"2026-11-30","dateModified":"2026-12-01"}</script></head><body><article class="prose"><nav class="breadcrumb">Home</nav><h1>Welcome</h1><p class="meta">2026</p><p>Useful <strong>content</strong></p><div class="ad-slot"></div></article></body></html>`)
	if err := st.importBlog(); err != nil {
		t.Fatal(err)
	}
	post, err := db.FindBlogPost("en", "welcome")
	if err != nil {
		t.Fatal(err)
	}
	if post.Title != "Welcome" || strings.Contains(post.Content, "breadcrumb") || strings.Contains(post.Content, `class="meta"`) || strings.Contains(post.Content, "ad-slot") || post.PublishedAt.Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("unexpected import: %+v", post)
	}
	post.Title = "Edited title"
	if err := db.UpdateBlogPost(post); err != nil {
		t.Fatal(err)
	}
	if err := st.importBlog(); err != nil {
		t.Fatal(err)
	}
	post, _ = db.GetBlogPost(post.ID)
	if post.Title != "Edited title" {
		t.Fatal("reimport overwrote editor changes")
	}
	if err := db.DeleteBlogPost(post.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.importBlog(); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"/blog/welcome", "/blog/welcome.html", "/blog/welcome.md", "/blog/welcome.html.md"} {
		w := serveStatic(st, http.MethodGet, route)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s resurrected deleted post: %d %s", route, w.Code, w.Body.String())
		}
	}
}

func TestBlogPublicPagesReflectStateAndEscapeMetadata(t *testing.T) {
	st := newTestStaticSite(t)
	db, err := database.NewDatabase(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st.s.db = db
	post := &database.BlogPost{Language: "vi", Slug: "xin-chao", Title: `Hello </title><script>bad()</script>`, Description: `A "quoted" description`, Content: "## Read me\n\nThe public body.", Format: "markdown", Status: "draft", Author: "ProxVN"}
	if err := db.CreateBlogPost(post); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"/vi/blog/xin-chao", "/vi/blog/xin-chao.html", "/vi/blog/xin-chao.md"} {
		if w := serveStatic(st, http.MethodGet, route); w.Code != 404 {
			t.Fatalf("draft exposed %s: %d", route, w.Code)
		}
	}
	post.Status = "published"
	if err := db.UpdateBlogPost(post); err != nil {
		t.Fatal(err)
	}
	w := serveStatic(st, http.MethodGet, "/vi/blog/xin-chao")
	if w.Code != 200 || strings.Contains(w.Body.String(), "</title><script>") || !strings.Contains(w.Body.String(), "The public body.") || !strings.Contains(w.Body.String(), `"@type":"BlogPosting"`) || !strings.Contains(w.Body.String(), `href="https://example.com/vi/blog/xin-chao"`) {
		t.Fatalf("bad public HTML: %d %s", w.Code, w.Body.String())
	}
	md := serveStatic(st, http.MethodGet, "/vi/blog/xin-chao.md")
	if md.Code != 200 || !strings.Contains(md.Body.String(), "## Read me") || !strings.Contains(md.Header().Get("Link"), "/vi/blog/xin-chao") || md.Header().Get("X-Robots-Tag") != "noindex" {
		t.Fatalf("bad Markdown: %d %s", md.Code, md.Body.String())
	}
	index := serveStatic(st, http.MethodGet, "/vi/blog/")
	if index.Code != 200 || !strings.Contains(index.Body.String(), `href="/vi/blog/index.md"`) || strings.Contains(index.Body.String(), `"@type":"BlogPosting"`) {
		t.Fatalf("bad index: %s", index.Body.String())
	}
	head := serveStatic(st, http.MethodHead, "/vi/blog/xin-chao")
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("ETag") == "" {
		t.Fatalf("bad HEAD: %+v", head)
	}
	post.Status = "draft"
	if err := db.UpdateBlogPost(post); err != nil {
		t.Fatal(err)
	}
	if w := serveStatic(st, http.MethodGet, "/vi/blog/xin-chao"); w.Code != 404 {
		t.Fatalf("unpublished post exposed: %d", w.Code)
	}
}

func TestBlogIndexPaginationGzipAndCacheInvalidation(t *testing.T) {
	st := newTestStaticSite(t)
	db, err := database.NewDatabase(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st.s.db = db

	for i := 0; i < blogPostsPerPage+3; i++ {
		p := &database.BlogPost{
			Language:    "en",
			Slug:        fmt.Sprintf("article-%02d", i),
			Title:       fmt.Sprintf("Article %02d", i),
			Description: "Summary line",
			Content:     strings.Repeat("Body sentence. ", 30),
			Format:      "markdown",
			Status:      "published",
		}
		if err := db.CreateBlogPost(p); err != nil {
			t.Fatal(err)
		}
	}

	// Page 1 shows pager and ?page=2 link, compressed when client accepts gzip.
	req := httptest.NewRequest(http.MethodGet, "/blog/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w1 := httptest.NewRecorder()
	st.ServeHTTP(w1, req)
	if w1.Code != http.StatusOK || w1.Header().Get("Content-Encoding") != "gzip" || w1.Header().Get("ETag") == "" {
		t.Fatalf("unexpected compressed blog index: code=%d headers=%v", w1.Code, w1.Header())
	}

	// Uncompressed page 2 shows remaining 3 posts and rel=prev link.
	w2 := serveStatic(st, http.MethodGet, "/blog/?page=2")
	if w2.Code != http.StatusOK || !strings.Contains(w2.Body.String(), `rel="prev"`) || !strings.Contains(w2.Body.String(), "Article 00") || strings.Contains(w2.Body.String(), fmt.Sprintf("Article %02d", blogPostsPerPage+2)) {
		t.Fatalf("unexpected page 2 body: code=%d %s", w2.Code, w2.Body.String())
	}

	// ?page=1 and invalid ?page=0 redirect cleanly to canonical /blog/.
	for _, redir := range []string{"/blog/?page=1", "/blog/?page=0", "/blog/?page=bad"} {
		rw := serveStatic(st, http.MethodGet, redir)
		if rw.Code != http.StatusMovedPermanently || rw.Header().Get("Location") != "/blog/" {
			t.Fatalf("expected 301 to /blog/ for %s, got %d %q", redir, rw.Code, rw.Header().Get("Location"))
		}
	}

	// Out-of-range page returns 404.
	if w99 := serveStatic(st, http.MethodGet, "/blog/?page=99"); w99.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for empty page 99, got %d", w99.Code)
	}

	// Conditional request hits cache with 304, then invalidates immediately on post edit.
	art := serveStatic(st, http.MethodGet, "/blog/article-00")
	if art.Code != http.StatusOK {
		t.Fatalf("article-00: %d", art.Code)
	}
	cond := httptest.NewRequest(http.MethodGet, "/blog/article-00", nil)
	cond.Header.Set("If-None-Match", art.Header().Get("ETag"))
	condW := httptest.NewRecorder()
	st.ServeHTTP(condW, cond)
	if condW.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for matching ETag, got %d", condW.Code)
	}
	stored, err := db.FindBlogPost("en", "article-00")
	if err != nil {
		t.Fatal(err)
	}
	stored.Content = "## Updated body marker\n\nFresh content."
	if err := db.UpdateBlogPost(stored); err != nil {
		t.Fatal(err)
	}
	after := serveStatic(st, http.MethodGet, "/blog/article-00")
	if after.Code != http.StatusOK || !strings.Contains(after.Body.String(), "Updated body marker") || after.Header().Get("ETag") == art.Header().Get("ETag") {
		t.Fatalf("cache failed to invalidate after DB update: %d %s", after.Code, after.Body.String())
	}

	// Search query filters matching posts and stays noindex.
	search := serveStatic(st, http.MethodGet, "/blog/?q=article-02")
	if search.Code != http.StatusOK || !strings.Contains(search.Body.String(), "Article 02") || strings.Contains(search.Body.String(), "Article 00") || !strings.Contains(search.Body.String(), `content="noindex,follow"`) {
		t.Fatalf("unexpected search page: %d %s", search.Code, search.Body.String())
	}
}
