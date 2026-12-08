package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/net/html"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/tunnel"
)

// Markdown never enables raw HTML. Imported HTML and rendered Markdown share
// one allowlist, so preview, public HTML and RSS use the same safe content.
var blogMarkdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify))

func renderBlogContent(post database.BlogPost) (string, error) {
	source := post.Content
	switch post.Format {
	case "", "markdown":
		var b bytes.Buffer
		if err := blogMarkdown.Convert([]byte(source), &b); err != nil {
			return "", err
		}
		source = b.String()
	case "html":
	default:
		return "", fmt.Errorf("unsupported article format")
	}
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "", err
	}
	allowed := map[string]bool{}
	for _, tag := range strings.Fields("p br hr h2 h3 h4 h5 h6 strong b em i s del a code pre blockquote ul ol li table thead tbody tfoot tr th td img figure figcaption details summary div span nav time") {
		allowed[tag] = true
	}
	drop := map[string]bool{}
	for _, tag := range strings.Fields("script style iframe object embed svg math form input textarea button select option template noscript link meta base audio video source") {
		drop[tag] = true
	}
	var clean func(*html.Node)
	clean = func(n *html.Node) {
		for child := n.FirstChild; child != nil; {
			next := child.NextSibling
			if child.Type == html.CommentNode || (child.Type == html.ElementNode && drop[child.Data]) {
				n.RemoveChild(child)
			} else {
				clean(child)
				if child.Type == html.ElementNode {
					if !allowed[child.Data] {
						for child.FirstChild != nil {
							grandchild := child.FirstChild
							child.RemoveChild(grandchild)
							n.InsertBefore(grandchild, child)
						}
						n.RemoveChild(child)
					} else {
						attrs := make([]html.Attribute, 0, len(child.Attr))
						for _, attr := range child.Attr {
							if attr.Namespace != "" {
								continue
							}
							keep := attr.Key == "title" || attr.Key == "aria-label"
							switch attr.Key {
							case "href":
								keep = child.Data == "a" && safeBlogURL(attr.Val, true)
							case "src":
								keep = child.Data == "img" && safeBlogURL(attr.Val, false)
							case "alt", "width", "height":
								keep = child.Data == "img"
							case "id":
								keep = strings.HasPrefix(child.Data, "h") && len(attr.Val) <= 120
							case "class":
								// Preserve the existing article's content conventions only.
								var classes []string
								for _, value := range strings.Fields(attr.Val) {
									switch value {
									case "lead", "callout", "table-wrap", "cmd", "p", "yes", "no":
										classes = append(classes, value)
										keep = true
									default:
										if child.Data == "code" && strings.HasPrefix(value, "language-") {
											classes = append(classes, value)
											keep = true
										}
									}
								}
								attr.Val = strings.Join(classes, " ")
							}
							if keep {
								attrs = append(attrs, attr)
							}
						}
						if child.Data == "img" {
							attrs = append(attrs, html.Attribute{Key: "loading", Val: "lazy"}, html.Attribute{Key: "decoding", Val: "async"})
						}
						if child.Data == "a" {
							attrs = append(attrs, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
						}
						child.Attr = attrs
					}
				}
			}
			child = next
		}
	}
	clean(doc)
	var b bytes.Buffer
	for node := doc.FirstChild; node != nil; node = node.NextSibling {
		if node.Type != html.DoctypeNode {
			if err := html.Render(&b, node); err != nil {
				return "", err
			}
		}
	}
	return b.String(), nil
}

func safeBlogURL(value string, link bool) bool {
	if strings.TrimSpace(value) != value || strings.ContainsAny(value, "\\\r\n\t\x00") || strings.HasPrefix(value, "//") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || u.Host != "" && u.Scheme == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "":
		return true
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return link
	}
	return false
}

// relatedBlogHTML links each article to its closest siblings. Without it every
// post is reachable only from the paginated index, which gives crawlers one
// weak internal link per article and leaves many "crawled, not indexed".
func (st *staticSite) relatedBlogHTML(post database.BlogPost) string {
	all, err := st.blogSummaries()
	if err != nil {
		return ""
	}
	related := relatedBlogPosts(post, all, 4)
	if len(related) == 0 {
		return ""
	}
	heading := "Related articles"
	if post.Language == "vi" {
		heading = "Bài viết liên quan"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<section class="related" aria-labelledby="related-heading"><h2 id="related-heading">%s</h2><ul>`, heading)
	for _, item := range related {
		fmt.Fprintf(&b, `<li><a href="%s">%s</a>`, htmlAttr(blogPostPath(item)), htmlAttr(item.Title))
		if item.Description != "" {
			fmt.Fprintf(&b, ` – %s`, htmlAttr(item.Description))
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ul></section>")
	return b.String()
}

var blogStopWords = map[string]bool{"the": true, "and": true, "for": true, "with": true, "your": true, "how": true, "to": true, "a": true, "of": true, "in": true, "on": true, "proxvn": true, "va": true, "cho": true, "cach": true, "khong": true, "can": true}

func blogKeywords(p database.BlogPost) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(p.Slug+" "+p.Title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127)
	}) {
		if len([]rune(w)) > 2 && !blogStopWords[w] {
			out[w] = true
		}
	}
	return out
}

// relatedBlogPosts ranks published posts in the same language by shared
// keywords, newest first on ties, so every article gains several in-links.
func relatedBlogPosts(post database.BlogPost, all []database.BlogPost, limit int) []database.BlogPost {
	own := blogKeywords(post)
	type scored struct {
		p     database.BlogPost
		score int
	}
	var cands []scored
	for _, item := range all {
		if item.Language != post.Language || item.Slug == post.Slug || item.Status != "published" {
			continue
		}
		n := 0
		for w := range blogKeywords(item) {
			if own[w] {
				n++
			}
		}
		cands = append(cands, scored{item, n})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		if !cands[i].p.UpdatedAt.Equal(cands[j].p.UpdatedAt) {
			return cands[i].p.UpdatedAt.After(cands[j].p.UpdatedAt)
		}
		return cands[i].p.Slug < cands[j].p.Slug
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}
	out := make([]database.BlogPost, len(cands))
	for i, c := range cands {
		out[i] = c.p
	}
	return out
}

func blogPostPath(post database.BlogPost) string {
	prefix := ""
	if post.Language == "vi" {
		prefix = "/vi"
	}
	return prefix + "/blog/" + post.Slug
}

const blogPostsPerPage = 20

// siteAssetRev is the cache-busting tag for /assets/{css,js}/site.* (served
// immutable for a year). Keep it equal to ASSET_REV in scripts/build-site.py.
const siteAssetRev = "mono20261208-agent1"

func (st *staticSite) blogSummaries() ([]database.BlogPost, error) {
	if st.s.db != nil {
		return st.s.db.ListBlogPostSummaries(false)
	}
	return st.bundledBlogPosts()
}

func (st *staticSite) blogFeedPosts(language string, limit int) ([]database.BlogPost, error) {
	if st.s.db != nil {
		return st.s.db.ListPublishedBlogPosts(language, limit)
	}
	return st.bundledBlogPosts()
}

func (st *staticSite) blogPage(language, q string, limit, offset int) ([]database.BlogPost, int, error) {
	if st.s.db != nil {
		return st.s.db.ListPublishedBlogPageFiltered(language, q, limit, offset)
	}
	all, err := st.bundledBlogPosts()
	if err != nil {
		return nil, 0, err
	}
	needle := strings.ToLower(strings.TrimSpace(q))
	filtered := make([]database.BlogPost, 0, len(all))
	for _, post := range all {
		if post.Language == language && post.Status == "published" {
			if needle != "" && !strings.Contains(strings.ToLower(post.Title+" "+post.Description+" "+post.Slug), needle) {
				continue
			}
			filtered = append(filtered, post)
		}
	}
	total := len(filtered)
	if offset >= total || limit <= 0 {
		return []database.BlogPost{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return filtered[offset:end], total, nil
}

func (st *staticSite) blogPostHTML(post database.BlogPost) (string, error) {
	post.Content = st.replacements().Replace(post.Content)
	return renderBlogContent(post)
}

// Import only once: subsequent frontend builds or upgrades must not overwrite
// editorial changes or resurrect deleted bundled articles.
func (st *staticSite) importBlog() error {
	if st.s.db == nil {
		return nil
	}
	posts, err := st.bundledBlogPosts()
	if err != nil || len(posts) == 0 {
		return err
	}
	return st.s.db.ImportBlogPosts(posts)
}

func blogNodeAttr(n *html.Node, name string) string {
	for _, attr := range n.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

func blogNodeText(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.TextNode {
			b.WriteString(node.Data)
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(n)
	return strings.TrimSpace(b.String())
}

func (st *staticSite) bundledBlogPosts() ([]database.BlogPost, error) {
	posts := make([]database.BlogPost, 0)
	for _, language := range []string{"en", "vi"} {
		dir := filepath.Join(st.root, "blog")
		if language == "vi" {
			dir = filepath.Join(st.root, "vi", "blog")
		}
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || entry.Name() == "index.html" || !strings.HasSuffix(entry.Name(), ".html") {
				continue
			}
			file := filepath.Join(dir, entry.Name())
			info, ok := regularFileWithin(st.root, file)
			if !ok {
				continue
			}
			raw, err := os.ReadFile(file) // #nosec G304 -- enumerated bundled article; regularFileWithin above verifies the resolved regular-file path stays inside the configured static root.
			if err != nil {
				return nil, err
			}
			doc, err := html.Parse(bytes.NewReader(raw))
			if err != nil {
				return nil, err
			}
			post := database.BlogPost{Language: language, Slug: strings.TrimSuffix(entry.Name(), ".html"), Status: "published", Format: "html", Author: "ProxVN", CreatedAt: info.ModTime().UTC(), UpdatedAt: info.ModTime().UTC()}
			var article *html.Node
			var visit func(*html.Node)
			visit = func(n *html.Node) {
				if n.Type == html.ElementNode {
					switch n.Data {
					case "article":
						article = n
					case "meta":
						if blogNodeAttr(n, "name") == "description" {
							post.Description = blogNodeAttr(n, "content")
						}
					case "h1":
						post.Title = blogNodeText(n)
					case "script":
						if blogNodeAttr(n, "type") == "application/ld+json" {
							var meta struct {
								Type      string `json:"@type"`
								Published string `json:"datePublished"`
								Modified  string `json:"dateModified"`
							}
							if json.Unmarshal([]byte(blogNodeText(n)), &meta) == nil && meta.Type == "BlogPosting" {
								for _, layout := range []string{time.RFC3339, "2006-01-02"} {
									if date, err := time.Parse(layout, meta.Published); err == nil {
										post.CreatedAt, post.PublishedAt = date, &date
									}
									if date, err := time.Parse(layout, meta.Modified); err == nil {
										post.UpdatedAt = date
									}
								}
							}
							return
						}
					}
				}
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					visit(c)
				}
			}
			visit(doc)
			if article == nil || post.Title == "" {
				continue
			}
			var content bytes.Buffer
			for c := article.FirstChild; c != nil; c = c.NextSibling {
				classes := strings.Fields(blogNodeAttr(c, "class"))
				skip := c.Data == "h1" || c.Data == "nav" && strings.Contains(blogNodeAttr(c, "class"), "breadcrumb")
				for _, class := range classes {
					if class == "meta" || class == "ad-slot" || class == "sponsor" {
						skip = true
					}
				}
				if !skip {
					if err := html.Render(&content, c); err != nil {
						return nil, err
					}
				}
			}
			post.Content = content.String()
			if post.PublishedAt == nil {
				date := post.CreatedAt
				post.PublishedAt = &date
			}
			posts = append(posts, post)
		}
	}
	sort.SliceStable(posts, func(i, j int) bool { return posts[i].PublishedAt.After(*posts[j].PublishedAt) })
	return posts, nil
}

func blogIndexPageURL(base, q string, page int) string {
	u := base + "/"
	vals := url.Values{}
	if strings.TrimSpace(q) != "" {
		vals.Set("q", strings.TrimSpace(q))
	}
	if page > 1 {
		vals.Set("page", strconv.Itoa(page))
	}
	if enc := vals.Encode(); enc != "" {
		return u + "?" + enc
	}
	return u
}

func blogPageNumbers(current, total int) []int {
	if total <= 7 {
		out := make([]int, total)
		for i := range out {
			out[i] = i + 1
		}
		return out
	}
	seen := map[int]bool{1: true, total: true}
	for i := current - 1; i <= current+1; i++ {
		if i >= 1 && i <= total {
			seen[i] = true
		}
	}
	out := make([]int, 0, 9)
	prev := 0
	for p := 1; p <= total; p++ {
		if !seen[p] {
			continue
		}
		if prev != 0 && p-prev > 1 {
			out = append(out, 0) // ellipsis
		}
		out = append(out, p)
		prev = p
	}
	return out
}

func blogPagerHTML(base, language, q string, pageNum, totalPages int) string {
	if totalPages <= 1 {
		return ""
	}
	prevLabel, nextLabel := "← Newer", "Older →"
	if language == "vi" {
		prevLabel, nextLabel = "← Bài mới hơn", "Bài cũ hơn →"
	}
	var b strings.Builder
	b.WriteString(`<nav class="blog-pager" aria-label="Pagination">`)
	if pageNum > 1 {
		fmt.Fprintf(&b, `<a rel="prev" href="%s">%s</a>`, htmlAttr(blogIndexPageURL(base, q, pageNum-1)), prevLabel)
	}
	b.WriteString(`<div class="blog-pages">`)
	for _, p := range blogPageNumbers(pageNum, totalPages) {
		if p == 0 {
			b.WriteString(`<span class="meta">…</span>`)
			continue
		}
		if p == pageNum {
			fmt.Fprintf(&b, `<span class="blog-page-cur" aria-current="page">%d</span>`, p)
		} else {
			fmt.Fprintf(&b, `<a href="%s">%d</a>`, htmlAttr(blogIndexPageURL(base, q, p)), p)
		}
	}
	b.WriteString(`</div>`)
	if pageNum < totalPages {
		fmt.Fprintf(&b, `<a rel="next" href="%s">%s</a>`, htmlAttr(blogIndexPageURL(base, q, pageNum+1)), nextLabel)
	}
	b.WriteString(`</nav>`)
	return b.String()
}

func (st *staticSite) serveBlog(w http.ResponseWriter, r *http.Request) bool {
	if st.s.db == nil {
		return false
	}
	p, language, prefix := r.URL.Path, "en", ""
	if strings.HasPrefix(p, "/vi/") {
		language, prefix = "vi", "/vi"
	}
	base := prefix + "/blog"
	if p != base && !strings.HasPrefix(p, base+"/") {
		return false
	}
	index := p == base || p == base+"/" || p == base+"/index.html" || p == base+"/index.md"
	explicitMD := strings.HasSuffix(p, ".md")
	markdown := explicitMD || acceptsMarkdown(r)
	canonical := base + "/"
	title, desc := "ProxVN Blog", "Guides, product updates and practical tutorials from ProxVN."
	if language == "vi" {
		desc = "Hướng dẫn thực hành, bài viết và cập nhật từ ProxVN."
	}

	if !index {
		slug := strings.TrimPrefix(p, base+"/")
		slug = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(slug, "/"), ".html"), ".md")
		expectedCanonical := base + "/" + slug
		// Fast path: cached entries exist only for verified published canonical URLs
		// at the current BlogRevision, so warm reads skip SQLite completely.
		if p == expectedCanonical || (explicitMD && p == expectedCanonical+".md") {
			ver := st.currentBlogCacheVersion()
			cacheKey := "blog:html:" + language + ":" + slug
			cacheCtl := htmlCacheControl
			if markdown {
				cacheKey = "blog:md:" + language + ":" + slug
				cacheCtl = "public, no-cache"
			}
			if cf := st.getGeneratedCache(cacheKey, ver); cf != nil {
				if markdown {
					setMarkdownHeaders(w, st.s.siteDomain(), expectedCanonical)
				} else {
					w.Header().Set("Vary", "Accept")
					setAgentLinkHeaders(w, expectedCanonical)
				}
				servePreparedFile(w, r, cf, cacheCtl, http.StatusOK)
				return true
			}
		}

		post, err := st.s.db.FindBlogPost(language, slug)
		if errors.Is(err, database.ErrBlogPostNotFound) || err == nil && post.Status != "published" {
			st.notFound(w, r)
			return true
		}
		if err != nil {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "Articles temporarily unavailable", http.StatusServiceUnavailable)
			return true
		}
		canonical = blogPostPath(*post)
		if !explicitMD && p != canonical {
			target := canonical
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently) // #nosec G710 -- canonical uses a fixed local /blog/ or /vi/blog/ prefix; the request contributes only a query suffix, never a scheme or authority.
			return true
		}
		if markdown {
			setMarkdownHeaders(w, st.s.siteDomain(), canonical)
			st.serveCachedGenerated(w, r, "blog:md:"+language+":"+slug, "text/markdown; charset=utf-8", "public, no-cache", func() (string, int, string, error) {
				body, err := st.blogPostHTML(*post)
				if err != nil {
					return "", http.StatusInternalServerError, "Article temporarily unavailable", err
				}
				md, err := publicMarkdownFromHTML("<article>"+body+"</article>", "https://"+st.s.siteDomain()+canonical)
				if err != nil {
					return "", http.StatusInternalServerError, "Article temporarily unavailable", err
				}
				return markdownAgentFrontMatter(st.s.siteDomain()) + "# " + post.Title + "\n\n" + post.Description + "\n\n" + md, http.StatusOK, "", nil
			})
			return true
		}
		w.Header().Set("Vary", "Accept")
		setAgentLinkHeaders(w, canonical)
		st.serveCachedGenerated(w, r, "blog:html:"+language+":"+slug, "text/html; charset=utf-8", htmlCacheControl, func() (string, int, string, error) {
			body, err := st.blogPostHTML(*post)
			if err != nil {
				return "", http.StatusInternalServerError, "Article temporarily unavailable", err
			}
			var content strings.Builder
			fmt.Fprintf(&content, `<article class="prose"><nav class="breadcrumb" aria-label="Breadcrumb"><a href="%s/">Home</a> / <a href="%s/">Blog</a></nav><h1>%s</h1><p class="meta"><time datetime="%s">%s</time> · %s</p>%s%s<div class="ad-slot" data-ad="docs_bottom"></div><div class="sponsor"></div></article>`, prefix, base, htmlAttr(post.Title), post.UpdatedAt.UTC().Format(time.RFC3339), post.UpdatedAt.UTC().Format("2006-01-02"), htmlAttr(post.Author), body, st.relatedBlogHTML(*post))
			return st.blogDocument(language, canonical, post.Title, post.Description, content.String(), post, ""), http.StatusOK, "", nil
		})
		return true
	}

	if !explicitMD && p != canonical {
		target := canonical
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently) // #nosec G710 -- canonical uses a fixed local /blog/ or /vi/blog/ prefix; the request contributes only a query suffix, never a scheme or authority.
		return true
	}

	if markdown {
		setMarkdownHeaders(w, st.s.siteDomain(), canonical)
		st.serveCachedGenerated(w, r, "blog:index:md:"+language, "text/markdown; charset=utf-8", "public, no-cache", func() (string, int, string, error) {
			posts, err := st.blogSummaries()
			if err != nil {
				return "", http.StatusServiceUnavailable, "Articles temporarily unavailable", err
			}
			var md strings.Builder
			md.WriteString(markdownAgentFrontMatter(st.s.siteDomain()))
			fmt.Fprintf(&md, "# %s\n\n%s\n\n", title, desc)
			for _, item := range posts {
				if item.Language != language {
					continue
				}
				fmt.Fprintf(&md, "- [%s](https://%s%s.md): %s\n", item.Title, st.s.siteDomain(), blogPostPath(item), item.Description)
			}
			return md.String(), http.StatusOK, "", nil
		})
		return true
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) > 80 {
		q = string([]rune(q)[:80])
	}
	pageNum := 1
	if rawPage := r.URL.Query().Get("page"); rawPage != "" {
		n, err := strconv.Atoi(rawPage)
		if err != nil || n <= 1 {
			http.Redirect(w, r, blogIndexPageURL(base, q, 1), http.StatusMovedPermanently) // #nosec G710 -- canonical is fixed local /blog/ or /vi/blog/.
			return true
		}
		pageNum = n
	}

	cacheKey := ""
	if q == "" {
		cacheKey = fmt.Sprintf("blog:index:html:%s:%d", language, pageNum)
		ver := st.currentBlogCacheVersion()
		if cf := st.getGeneratedCache(cacheKey, ver); cf != nil {
			w.Header().Set("Vary", "Accept")
			setAgentLinkHeaders(w, canonical)
			servePreparedFile(w, r, cf, "public, max-age=60, must-revalidate", http.StatusOK)
			return true
		}
	}

	posts, total, err := st.blogPage(language, q, blogPostsPerPage, (pageNum-1)*blogPostsPerPage)
	if err != nil {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "Articles temporarily unavailable", http.StatusServiceUnavailable)
		return true
	}
	if pageNum > 1 && len(posts) == 0 {
		st.notFound(w, r)
		return true
	}
	totalPages := (total + blogPostsPerPage - 1) / blogPostsPerPage
	if totalPages == 0 {
		totalPages = 1
	}
	pageCanonical := blogIndexPageURL(base, q, pageNum)
	if q != "" {
		// Search result permutations point canonical back to /blog/ and stay noindex.
		pageCanonical = blogIndexPageURL(base, "", 1)
	}
	pageTitle := title
	if pageNum > 1 {
		if language == "vi" {
			pageTitle = fmt.Sprintf("%s – Trang %d", title, pageNum)
		} else {
			pageTitle = fmt.Sprintf("%s – Page %d", title, pageNum)
		}
	}
	var pagerHead strings.Builder
	siteBase := "https://" + st.s.siteDomain()
	if q != "" {
		pagerHead.WriteString("noindex")
	} else {
		if pageNum > 1 {
			fmt.Fprintf(&pagerHead, `<link rel="prev" href="%s">`, htmlAttr(siteBase+blogIndexPageURL(base, "", pageNum-1)))
		}
		if pageNum < totalPages {
			fmt.Fprintf(&pagerHead, `<link rel="next" href="%s">`, htmlAttr(siteBase+blogIndexPageURL(base, "", pageNum+1)))
		}
	}

	renderIndex := func() string {
		searchPh, searchBtn, clearBtn := "Search articles…", "Search", "Clear"
		if language == "vi" {
			searchPh, searchBtn, clearBtn = "Tìm bài viết…", "Tìm", "Xóa lọc"
		}
		var content strings.Builder
		fmt.Fprintf(&content, `<h1>%s</h1><p class="lead">%s</p><p><a href="%s/rss.xml">RSS</a> · <a href="/sitemap.xml">Sitemap</a> · <a href="/llms.txt">AI / Markdown</a></p>`, htmlAttr(title), htmlAttr(desc), prefix)
		fmt.Fprintf(&content, `<form class="blog-search" method="get" action="%s/"><input type="search" name="q" value="%s" placeholder="%s" maxlength="80" aria-label="%s"><button type="submit">%s</button>`, htmlAttr(base), htmlAttr(q), htmlAttr(searchPh), htmlAttr(searchPh), searchBtn)
		if q != "" {
			fmt.Fprintf(&content, `<a href="%s/">%s</a>`, htmlAttr(base), clearBtn)
		}
		content.WriteString(`</form><div class="grid grid-2">`)
		for _, item := range posts {
			fmt.Fprintf(&content, `<a class="card" href="%s"><span class="pill">%s</span><h2>%s</h2><p>%s</p></a>`, htmlAttr(blogPostPath(item)), item.UpdatedAt.UTC().Format("2006-01-02"), htmlAttr(item.Title), htmlAttr(item.Description))
		}
		if len(posts) == 0 {
			if q != "" {
				if language == "vi" {
					content.WriteString("<p>Không tìm thấy bài viết phù hợp.</p>")
				} else {
					content.WriteString("<p>No matching articles found.</p>")
				}
			} else if language == "vi" {
				content.WriteString("<p>Chưa có bài viết được xuất bản.</p>")
			} else {
				content.WriteString("<p>No published articles yet.</p>")
			}
		}
		content.WriteString(`</div>`)
		content.WriteString(blogPagerHTML(base, language, q, pageNum, totalPages))
		content.WriteString(`<div class="ad-slot" data-ad="docs_bottom"></div><div class="sponsor" style="margin-top:20px"></div>`)
		return st.blogDocument(language, pageCanonical, pageTitle, desc, content.String(), nil, pagerHead.String())
	}

	w.Header().Set("Vary", "Accept")
	setAgentLinkHeaders(w, pageCanonical)
	if q != "" {
		serveGenerated(w, r, "text/html; charset=utf-8", "private, no-cache", renderIndex())
		return true
	}
	st.serveCachedGenerated(w, r, cacheKey, "text/html; charset=utf-8", htmlCacheControl, func() (string, int, string, error) {
		return renderIndex(), http.StatusOK, "", nil
	})
	return true
}

func (st *staticSite) blogDocument(language, canonical, title, desc, body string, post *database.BlogPost, extraHead string) string {
	prefix, home, docs, install, published := "", "Home", "Docs", "Install", "Blog"
	if language == "vi" {
		prefix, home, docs, install, published = "/vi", "Trang chủ", "Tài liệu", "Cài đặt", "Bài viết"
	}
	robots := "index,follow,max-image-preview:large"
	if extraHead == "noindex" {
		robots = "noindex,follow"
		extraHead = ""
	}
	base := "https://" + st.s.siteDomain()
	var head strings.Builder
	fmt.Fprintf(&head, `<!doctype html><html lang="%s"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>%s</title><meta name="description" content="%s"><meta name="robots" content="%s"><link rel="canonical" href="%s"><meta property="og:type" content="%s"><meta property="og:site_name" content="ProxVN"><meta property="og:title" content="%s"><meta property="og:description" content="%s"><meta property="og:url" content="%s"><meta property="og:image" content="%s/assets/img/og.png"><meta name="twitter:card" content="summary_large_image"><link rel="icon" href="/favicon.ico" sizes="48x48"><link rel="icon" href="/favicon.svg" type="image/svg+xml"><link rel="icon" href="/assets/img/icon-192.png" sizes="192x192" type="image/png"><link rel="apple-touch-icon" href="/assets/img/icon-192.png"><link rel="stylesheet" href="/assets/css/site.css?v=%s"><style>main.blog-page{padding-block:40px 64px}.blog-page .prose{margin-inline:auto}.blog-page img{max-width:100%%;height:auto}.blog-page pre{overflow:auto}.blog-page table{display:block;overflow:auto}.blog-nav{display:flex;flex-wrap:wrap;gap:16px;align-items:center;padding-block:16px}.blog-search{display:flex;flex-wrap:wrap;gap:8px;margin:16px 0 22px;align-items:center}.blog-search input{flex:1;min-width:220px;max-width:420px;padding:9px 12px;border:1px solid var(--line,#e5e5e5);border-radius:8px;background:var(--bg,#fff);color:inherit;font:inherit}.blog-search button,.blog-search a,.blog-pager a,.blog-page-cur{display:inline-flex;align-items:center;padding:8px 14px;border:1px solid var(--line,#e5e5e5);border-radius:8px;text-decoration:none;background:transparent;color:inherit;font:inherit;cursor:pointer}.blog-page-cur{background:var(--ink,#141414);color:var(--bg,#fff);border-color:var(--ink,#141414);cursor:default}.blog-pager{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-top:24px;flex-wrap:wrap}.blog-pages{display:flex;flex-wrap:wrap;gap:6px;align-items:center}</style>`, language, htmlAttr(title), htmlAttr(desc), robots, htmlAttr(base+canonical), map[bool]string{true: "article", false: "website"}[post != nil], htmlAttr(title), htmlAttr(desc), htmlAttr(base+canonical), htmlAttr(base), htmlAttr(tunnel.Version+"-"+siteAssetRev))
	discoveryRel := strings.TrimPrefix(strings.SplitN(canonical, "?", 2)[0], "/") + ".html"
	if strings.HasSuffix(strings.SplitN(canonical, "?", 2)[0], "/") {
		discoveryRel = strings.TrimPrefix(strings.SplitN(canonical, "?", 2)[0], "/") + "index.html"
	}
	head.WriteString(st.discoveryHead(discoveryRel))
	if extraHead != "" {
		head.WriteString(extraHead)
	}
	if post != nil {
		ld := map[string]any{"@context": "https://schema.org", "@type": "BlogPosting", "headline": title, "description": desc, "inLanguage": language, "mainEntityOfPage": base + canonical, "image": base + "/assets/img/og.png", "author": map[string]string{"@type": "Organization", "name": post.Author}, "dateModified": post.UpdatedAt.UTC().Format(time.RFC3339)}
		if post.PublishedAt != nil {
			ld["datePublished"] = post.PublishedAt.UTC().Format(time.RFC3339)
		}
		data, _ := json.Marshal(ld)
		fmt.Fprintf(&head, `<script type="application/ld+json">%s</script>`, data)
	}
	alt := "/blog/"
	if language == "en" {
		alt = "/vi/blog/"
	}
	if post != nil {
		otherLanguage := "vi"
		if language == "vi" {
			otherLanguage = "en"
		}
		if ok, err := st.s.db.HasPublishedBlogPost(otherLanguage, post.Slug); err == nil && ok {
			alt = blogPostPath(database.BlogPost{Language: otherLanguage, Slug: post.Slug})
			fmt.Fprintf(&head, `<link rel="alternate" hreflang="%s" href="%s"><link rel="alternate" hreflang="%s" href="%s">`, language, htmlAttr(base+canonical), otherLanguage, htmlAttr(base+alt))
		}
	}
	head.WriteString(st.headInjection(serviceSettings()))
	header, footer, ok := st.blogChrome(language, alt)
	if !ok {
		header = fmt.Sprintf(`<header class="container"><nav class="blog-nav" aria-label="Main"><a class="brand" href="%s/">ProxVN</a><a href="%s/">%s</a><a href="%s/docs/">%s</a><a href="%s/download">%s</a><a href="%s/blog/" aria-current="page">%s</a><a href="%s">%s</a><a href="/console/">Console</a></nav></header>`, prefix, prefix, home, prefix, docs, prefix, install, prefix, published, htmlAttr(alt), map[string]string{"en": "Tiếng Việt", "vi": "English"}[language])
		footer = fmt.Sprintf(`<footer class="site-footer"><div class="container"><p>© %d ProxVN · <a href="%s/privacy">Privacy</a> · <a href="%s/terms">Terms</a></p></div></footer>`, time.Now().Year(), prefix, prefix)
	}
	skip := "Skip to content"
	if language == "vi" {
		skip = "Đến nội dung"
	}
	fmt.Fprintf(&head, `</head><body><a class="skip" href="#main">%s</a><div class="announce" role="status"></div>%s<main id="main" class="container blog-page">%s</main><nav class="container blog-nav" aria-label="Content formats"><a href="%s/rss.xml">RSS</a><a href="/sitemap.xml">Sitemap</a><a href="/llms.txt">AI / Markdown</a></nav>%s<script src="/assets/js/site.js?v=%s" defer></script></body></html>`, skip, header, body, prefix, footer, htmlAttr(tunnel.Version+"-"+siteAssetRev))
	return string(reserveAdSlots([]byte(head.String()), serviceSettings()))
}

// Log import failure rather than quietly claiming the editor is populated.
func (st *staticSite) initializeBlog() {
	if err := st.importBlog(); err != nil {
		log.Printf("[blog] import bundled articles: %v", err)
	}
}
