package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"proxvn/backend/internal/database"
)

func newDiscoveryBlogSite(t *testing.T) *staticSite {
	t.Helper()
	st := newTestStaticSite(t)
	db, err := database.NewDatabase(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	st.s.db = db
	return st
}

func discoveryPost(t *testing.T, st *staticSite, language, slug, status string) *database.BlogPost {
	t.Helper()
	post := &database.BlogPost{Language: language, Slug: slug, Status: status, Title: "Title & <example> " + slug,
		Description: "A guide with <markup> & details.", Content: "## Guide\n\nUse `proxvn http 3000`.", Format: "markdown"}
	if err := st.s.db.CreateBlogPost(post); err != nil {
		t.Fatal(err)
	}
	return post
}

func TestRSSOnlyContainsPublishedPostsInRequestedLanguage(t *testing.T) {
	st := newDiscoveryBlogSite(t)
	en := discoveryPost(t, st, "en", "english-guide", "published")
	en.Content = `## Full article

Read [the guide](/docs/client) and ![diagram](/assets/img/og.png).

<script>rss-secret</script>`
	if err := st.s.db.UpdateBlogPost(en); err != nil {
		t.Fatal(err)
	}
	vi := discoveryPost(t, st, "vi", "huong-dan", "published")
	discoveryPost(t, st, "en", "private-draft", "draft")
	deleted := discoveryPost(t, st, "en", "deleted-guide", "published")
	if err := st.s.db.DeleteBlogPost(deleted.ID); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path     string
		language string
		post     *database.BlogPost
	}{
		{"/rss.xml", "en", en}, {"/feed.xml", "en", en}, {"/vi/rss.xml", "vi", vi}, {"/vi/feed.xml", "vi", vi},
	} {
		t.Run(test.path, func(t *testing.T) {
			w := serveStatic(st, http.MethodGet, test.path)
			var doc rssDocument
			if w.Code != http.StatusOK || xml.Unmarshal(w.Body.Bytes(), &doc) != nil {
				t.Fatalf("invalid RSS: %d %s", w.Code, w.Body.String())
			}
			if doc.Version != "2.0" || doc.Channel.Language != test.language || len(doc.Channel.Items) != 1 {
				t.Fatalf("wrong feed contents: %+v", doc)
			}
			item := doc.Channel.Items[0]
			if item.Title != test.post.Title || item.Description != test.post.Description || item.Link != "https://example.com"+blogPostPath(*test.post) || !item.GUID.Permalink {
				t.Fatalf("RSS fields changed after XML decoding: %+v", item)
			}
			if _, err := time.Parse(time.RFC1123Z, item.Published); err != nil {
				t.Fatalf("invalid publication date %q: %v", item.Published, err)
			}
			if strings.Contains(w.Body.String(), "private-draft") || strings.Contains(w.Body.String(), "deleted-guide") {
				t.Fatal("feed exposed draft or deleted post")
			}
			if test.language == "en" {
				var full struct {
					Channel struct {
						Items []struct {
							Content string `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
						} `xml:"item"`
					} `xml:"channel"`
				}
				if err := xml.Unmarshal(w.Body.Bytes(), &full); err != nil || len(full.Channel.Items) != 1 {
					t.Fatalf("invalid full-content feed: %v %s", err, w.Body.String())
				}
				content := full.Channel.Items[0].Content
				for _, required := range []string{"Full article", `href="https://example.com/docs/client"`, `src="https://example.com/assets/img/og.png"`} {
					if !strings.Contains(content, required) {
						t.Fatalf("full RSS content omitted %q: %s", required, content)
					}
				}
				if strings.Contains(content, "rss-secret") || strings.Contains(content, "<script") {
					t.Fatalf("RSS HTML was not sanitized: %s", content)
				}
			}
		})
	}
}

func TestDiscoveryRoutesRespectHEADAndConditionalRequests(t *testing.T) {
	st := newDiscoveryBlogSite(t)
	discoveryPost(t, st, "en", "hello", "published")
	writeStaticFixture(t, st, "docs/example.html", `<html><head><title>Example</title></head><body><main><article><h1>Example</h1><p>Example content.</p></article></main></body></html>`)
	for _, target := range []string{"/rss.xml", "/vi/rss.xml", "/llms.txt", "/docs/example.md"} {
		t.Run(target, func(t *testing.T) {
			get := serveStatic(st, http.MethodGet, target)
			head := serveStatic(st, http.MethodHead, target)
			if get.Code != http.StatusOK || head.Code != http.StatusOK || head.Body.Len() != 0 || get.Header().Get("Content-Type") != head.Header().Get("Content-Type") || get.Header().Get("Content-Length") != head.Header().Get("Content-Length") {
				t.Fatalf("GET/HEAD mismatch: GET=%d %v HEAD=%d %v %q", get.Code, get.Header(), head.Code, head.Header(), head.Body.String())
			}
			request := httptest.NewRequest(http.MethodGet, target, nil)
			request.Header.Set("If-None-Match", get.Header().Get("ETag"))
			w := httptest.NewRecorder()
			st.ServeHTTP(w, request)
			if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
				t.Fatalf("conditional request returned %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestDiscoveryNeverReintroducesBundledDraftOrDeletedArticles(t *testing.T) {
	st := newDiscoveryBlogSite(t)
	for _, slug := range []string{"draft-guide", "deleted-guide", "unmanaged-old-file"} {
		writeStaticFixture(t, st, "blog/"+slug+".html", "<html><head></head><body><article><h1>Stale bundled post</h1></article></body></html>")
	}
	discoveryPost(t, st, "en", "public-guide", "published")
	discoveryPost(t, st, "en", "draft-guide", "draft")
	deleted := discoveryPost(t, st, "en", "deleted-guide", "published")
	if err := st.s.db.DeleteBlogPost(deleted.ID); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/sitemap.xml", "/rss.xml", "/llms.txt"} {
		w := serveStatic(st, http.MethodGet, target)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "/blog/public-guide") {
			t.Fatalf("published article absent: %s %d %s", target, w.Code, w.Body.String())
		}
		for _, forbidden := range []string{"draft-guide", "deleted-guide", "unmanaged-old-file"} {
			if strings.Contains(w.Body.String(), forbidden) {
				t.Fatalf("%s exposed %s: %s", target, forbidden, w.Body.String())
			}
		}
	}
	for _, target := range []string{"/blog/draft-guide.md", "/blog/deleted-guide.md", "/blog/unmanaged-old-file.md", "/blog/draft-guide.html.md", "/blog/deleted-guide.html.md", "/blog/unmanaged-old-file.html.md"} {
		if w := serveStatic(st, http.MethodGet, target); w.Code != http.StatusNotFound {
			t.Fatalf("stale Markdown route %s returned %d", target, w.Code)
		}
	}
}

func TestPublishedPostRemovedFromDiscoveryAfterUnpublish(t *testing.T) {
	st := newDiscoveryBlogSite(t)
	post := discoveryPost(t, st, "en", "withdrawn-guide", "published")
	before := make(map[string]string)
	for _, target := range []string{"/rss.xml", "/sitemap.xml", "/llms.txt"} {
		w := serveStatic(st, http.MethodGet, target)
		if !strings.Contains(w.Body.String(), post.Slug) {
			t.Fatalf("published article missing from %s", target)
		}
		before[target] = w.Header().Get("ETag")
	}
	post.Status = "draft"
	if err := st.s.db.UpdateBlogPost(post); err != nil {
		t.Fatal(err)
	}
	for target, oldTag := range before {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		request.Header.Set("If-None-Match", oldTag)
		w := httptest.NewRecorder()
		st.ServeHTTP(w, request)
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), post.Slug) || w.Header().Get("ETag") == oldTag {
			t.Fatalf("unpublished article remained cached at %s: %d %v %s", target, w.Code, w.Header(), w.Body.String())
		}
	}
}

func TestPublicMarkdownPreservesArticleAndDropsSiteControls(t *testing.T) {
	source := `<html><head><title>Example</title><script>head secret</script></head><body><header>Site menu</header><main><aside>Sidebar links</aside><article><nav>Breadcrumb</nav><h1>Guide &amp; examples</h1><p>Run <code>proxvn http 3000</code>, then <a href="../download">install</a>.</p><pre><code>line one
  line two

line four</code><button>Copy code</button></pre><ul><li>First</li><li>Second</li></ul><table><tr><th>Command</th><th>Purpose</th></tr><tr><td>http</td><td>Web</td></tr></table><a href="javascript:alert(1)">unsafe link</a><script>secret script</script><style>hidden css</style><div class="ad-slot">Advertisement</div><div class="sponsor">Sponsor</div></article></main><footer>Footer links</footer></body></html>`
	md, err := publicMarkdownFromHTML(source, "https://example.com/docs/example")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"# Guide & examples", "proxvn http 3000", "https://example.com/download", "line one\n  line two\n\nline four", "- First", "- Second", "| Command | Purpose |", "Source: https://example.com/docs/example"} {
		if !strings.Contains(md, required) {
			t.Fatalf("Markdown omitted %q:\n%s", required, md)
		}
	}
	for _, forbidden := range []string{"Site menu", "Sidebar links", "Breadcrumb", "Copy code", "javascript:", "secret", "hidden css", "Advertisement", "Sponsor", "Footer links"} {
		if strings.Contains(md, forbidden) {
			t.Fatalf("Markdown exposed %q:\n%s", forbidden, md)
		}
	}
}

func TestPublicMarkdownRoutesCanonicalAndPrivateBoundaries(t *testing.T) {
	st := newTestStaticSite(t)
	for _, rel := range []string{"index.html", "docs/index.html", "docs/example.html", "vi/docs/example.html", "console/index.html", "404.html"} {
		writeStaticFixture(t, st, rel, `<html><head><title>Example</title></head><body><main><h1>Example</h1><p>ProxVN article</p></main></body></html>`)
	}
	writeStaticFixture(t, st, "private.html", `<html><head><meta name="robots" content="noindex,follow"></head><body><main>Not public</main></body></html>`)
	for _, target := range []string{"/index.md", "/docs/index.md", "/docs/example.md", "/vi/docs/example.md"} {
		w := serveStatic(st, http.MethodGet, target)
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/markdown") || !strings.Contains(w.Header().Get("Link"), `rel="canonical"`) {
			t.Fatalf("Markdown failed: %s %d %v %s", target, w.Code, w.Header(), w.Body.String())
		}
	}
	if w := serveStatic(st, http.MethodGet, "/docs/example.html.md?ref=guide"); w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/docs/example.md?ref=guide" {
		t.Fatalf("Markdown alias returned %d %v", w.Code, w.Header())
	}
	for _, target := range []string{"/console/index.md", "/404.md", "/private.md", "/missing.md"} {
		if w := serveStatic(st, http.MethodGet, target); w.Code != http.StatusNotFound {
			t.Fatalf("private/nonexistent Markdown route %s returned %d", target, w.Code)
		}
	}
	for _, target := range []string{"/docs/example", "/vi/docs/example"} {
		w := serveStatic(st, http.MethodGet, target)
		if !strings.Contains(w.Body.String(), `type="text/markdown"`) || !strings.Contains(w.Body.String(), `href="/llms.txt"`) {
			t.Fatalf("HTML lacks Markdown discovery: %s", w.Body.String())
		}
	}
}

func TestAgentReadyDiscoveryNegotiationAndCatalogs(t *testing.T) {
	st := newDiscoveryBlogSite(t)
	discoveryPost(t, st, "en", "ssh-guide", "published")
	writeStaticFixture(t, st, "index.html", `<html><head><title>ProxVN</title><meta name="description" content="Share localhost apps."></head><body><main><h1>ProxVN</h1><p>Expose local HTTP and SSH tunnels.</p></main></body></html>`)
	writeStaticFixture(t, st, "docs/index.html", `<html><head><title>Docs</title><meta name="description" content="ProxVN docs."></head><body><main><h1>Docs</h1><p>Client and SSH quick start.</p></main></body></html>`)
	writeStaticFixture(t, st, "console/index.html", `<html><head><title>Console</title></head><body><main>Private Console</main></body></html>`)
	writeStaticFixture(t, st, "private.html", `<html><head><meta name="robots" content="noindex,follow"></head><body><main>Private</main></body></html>`)

	robots := serveStatic(st, http.MethodGet, "/robots.txt")
	if robots.Code != http.StatusOK || !strings.Contains(robots.Body.String(), "Content-Signal: ai-train=yes, search=yes, ai-input=yes") {
		t.Fatalf("robots.txt missing Content-Signal: %d %s", robots.Code, robots.Body.String())
	}

	homeHTML := serveStatic(st, http.MethodGet, "/")
	if homeHTML.Code != http.StatusOK || !strings.HasPrefix(homeHTML.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("home HTML failed: %d %v", homeHTML.Code, homeHTML.Header())
	}
	if link := homeHTML.Header().Get("Link"); !strings.Contains(link, `rel="api-catalog"`) || !strings.Contains(link, `rel="service-doc"`) || !strings.Contains(link, `rel="sitemap"`) {
		t.Fatalf("home HTML missing Link header relations: %q", link)
	}
	if vary := strings.Join(homeHTML.Header().Values("Vary"), ", "); !strings.Contains(vary, "Accept") {
		t.Fatalf("home HTML missing Vary: Accept: %q", vary)
	}
	if !strings.Contains(homeHTML.Body.String(), `name="agent:endpoint"`) || !strings.Contains(homeHTML.Body.String(), `rel="ai-catalog"`) {
		t.Fatalf("home HTML missing agent discovery head tags: %s", homeHTML.Body.String())
	}

	for _, target := range []string{"/", "/docs/", "/blog/", "/blog/ssh-guide"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Accept", "text/markdown, text/html;q=0.8")
		w := httptest.NewRecorder()
		st.ServeHTTP(w, req)
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/markdown") || w.Header().Get("X-Markdown-Tokens") == "" || !strings.Contains(strings.Join(w.Header().Values("Vary"), ", "), "Accept") {
			t.Fatalf("Markdown negotiation failed on %s: %d %v %s", target, w.Code, w.Header(), w.Body.String())
		}
	}

	for _, blocked := range []string{"/console/", "/private"} {
		req := httptest.NewRequest(http.MethodGet, blocked, nil)
		req.Header.Set("Accept", "text/markdown")
		w := httptest.NewRecorder()
		st.ServeHTTP(w, req)
		if strings.HasPrefix(w.Header().Get("Content-Type"), "text/markdown") {
			t.Fatalf("non-public route %s must not negotiate Markdown", blocked)
		}
	}

	apiCat := serveStatic(st, http.MethodGet, "/.well-known/api-catalog")
	if apiCat.Code != http.StatusOK || !strings.Contains(apiCat.Header().Get("Content-Type"), "application/linkset+json") || !strings.Contains(apiCat.Body.String(), "/openapi.json") {
		t.Fatalf("api-catalog invalid: %d %v %s", apiCat.Code, apiCat.Header(), apiCat.Body.String())
	}

	openapi := serveStatic(st, http.MethodGet, "/openapi.json")
	if openapi.Code != http.StatusOK || !strings.Contains(openapi.Body.String(), `"/api/public/stats"`) {
		t.Fatalf("openapi.json invalid: %d %s", openapi.Code, openapi.Body.String())
	}

	ard := serveStatic(st, http.MethodGet, "/.well-known/ai-catalog.json")
	if ard.Code != http.StatusOK || ard.Header().Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(ard.Body.String(), `"specVersion": "1.0"`) || !strings.Contains(ard.Body.String(), `"identifier": "urn:air:`) {
		t.Fatalf("ai-catalog.json invalid: %d %v %s", ard.Code, ard.Header(), ard.Body.String())
	}

	poppy := serveStatic(st, http.MethodGet, "/.well-known/poppy.json")
	if poppy.Code != http.StatusOK || !strings.Contains(poppy.Body.String(), `"protocol_version": "0.1"`) {
		t.Fatalf("poppy.json invalid: %d %s", poppy.Code, poppy.Body.String())
	}

	skillsIdx := serveStatic(st, http.MethodGet, "/.well-known/agent-skills/index.json")
	if skillsIdx.Code != http.StatusOK {
		t.Fatalf("skills index failed: %d %s", skillsIdx.Code, skillsIdx.Body.String())
	}
	var parsedSkills struct {
		Schema string `json:"$schema"`
		Skills []struct {
			Name   string `json:"name"`
			Type   string `json:"type"`
			URL    string `json:"url"`
			Digest string `json:"digest"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(skillsIdx.Body.Bytes(), &parsedSkills); err != nil || len(parsedSkills.Skills) < 2 {
		t.Fatalf("invalid skills index JSON: %v %s", err, skillsIdx.Body.String())
	}
	for _, skill := range parsedSkills.Skills {
		doc := serveStatic(st, http.MethodGet, "/.well-known/agent-skills/"+skill.Name+"/SKILL.md")
		if doc.Code != http.StatusOK || !strings.HasPrefix(doc.Header().Get("Content-Type"), "text/markdown") {
			t.Fatalf("skill doc %s failed: %d", skill.Name, doc.Code)
		}
		sum := sha256.Sum256(doc.Body.Bytes())
		wantDigest := "sha256:" + hex.EncodeToString(sum[:])
		if wantDigest != skill.Digest {
			t.Fatalf("skill %s digest mismatch: got %s want %s", skill.Name, wantDigest, skill.Digest)
		}
	}

	search := serveStatic(st, http.MethodGet, "/.well-known/search?q=ssh")
	if search.Code != http.StatusOK || search.Header().Get("Accept-Query") != "q" || !strings.HasPrefix(search.Body.String(), "# Search results for: ssh") || !strings.Contains(search.Body.String(), "/blog/ssh-guide") {
		t.Fatalf("agent search failed: %d %v %s", search.Code, search.Header(), search.Body.String())
	}
}
