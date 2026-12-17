package main

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// Discovery routes share the same published records as the HTML blog. Drafts
// and deleted articles must never reappear through an older generated file.
func (st *staticSite) serveDiscovery(w http.ResponseWriter, r *http.Request) bool {
	if st.serveAgentReady(w, r) {
		return true
	}
	switch r.URL.Path {
	case "/rss.xml", "/feed.xml":
		st.rss(w, r, "en")
		return true
	case "/vi/rss.xml", "/vi/feed.xml":
		st.rss(w, r, "vi")
		return true
	case "/llms.txt":
		st.llms(w, r)
		return true
	}
	return st.staticMarkdown(w, r)
}

type rssDocument struct {
	XMLName      xml.Name   `xml:"rss"`
	Version      string     `xml:"version,attr"`
	ContentXMLNS string     `xml:"xmlns:content,attr"`
	Channel      rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string    `xml:"title"`
	Link          string    `xml:"link"`
	Description   string    `xml:"description"`
	Language      string    `xml:"language"`
	LastBuildDate string    `xml:"lastBuildDate,omitempty"`
	Items         []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string     `xml:"title"`
	Link        string     `xml:"link"`
	GUID        rssGUID    `xml:"guid"`
	Description string     `xml:"description"`
	Published   string     `xml:"pubDate,omitempty"`
	Content     rssContent `xml:"content:encoded"`
}

type rssContent struct {
	HTML string `xml:",cdata"`
}

type rssGUID struct {
	Permalink bool   `xml:"isPermaLink,attr"`
	Value     string `xml:",chardata"`
}

func (st *staticSite) rss(w http.ResponseWriter, r *http.Request, language string) {
	st.serveCachedGenerated(w, r, "discovery:rss:"+language, "application/rss+xml; charset=utf-8", "public, max-age=60, must-revalidate", func() (string, int, string, error) {
		posts, err := st.blogFeedPosts(language, 50)
		if err != nil {
			return "", http.StatusServiceUnavailable, "Feed temporarily unavailable", err
		}
		base := "https://" + st.s.siteDomain()
		listing := "/blog/"
		description := "Published ProxVN guides, tutorials and updates."
		if language == "vi" {
			listing = "/vi/blog/"
			description = "Bài hướng dẫn, kinh nghiệm và cập nhật đã xuất bản của ProxVN."
		}
		channel := rssChannel{Title: "ProxVN Blog", Link: base + listing, Description: description, Language: language}
		var latest time.Time
		for _, post := range posts {
			if post.Language != language || post.Status != "published" {
				continue
			}
			link := base + blogPostPath(post)
			item := rssItem{Title: post.Title, Link: link, GUID: rssGUID{Permalink: true, Value: link}, Description: post.Description}
			body, err := st.blogPostHTML(post)
			if err == nil {
				body, err = absoluteRSSHTML(body, link)
			}
			if err != nil {
				return "", http.StatusServiceUnavailable, "Feed temporarily unavailable", err
			}
			item.Content.HTML = body
			if post.PublishedAt != nil && !post.PublishedAt.IsZero() {
				item.Published = post.PublishedAt.UTC().Format(time.RFC1123Z)
			}
			if post.UpdatedAt.After(latest) {
				latest = post.UpdatedAt
			}
			channel.Items = append(channel.Items, item)
			if len(channel.Items) >= 50 {
				break
			}
		}
		if !latest.IsZero() {
			channel.LastBuildDate = latest.UTC().Format(time.RFC1123Z)
		}
		body, err := xml.MarshalIndent(rssDocument{Version: "2.0", ContentXMLNS: "http://purl.org/rss/1.0/modules/content/", Channel: channel}, "", "  ")
		if err != nil {
			return "", http.StatusInternalServerError, "Feed temporarily unavailable", err
		}
		return xml.Header + string(body) + "\n", http.StatusOK, "", nil
	})
}

// Feed readers do not share the website's base URL. Keep destinations usable
// when article HTML is read outside the site, after the normal sanitizer runs.
func absoluteRSSHTML(source, articleURL string) (string, error) {
	base, err := url.Parse(articleURL)
	if err != nil {
		return "", err
	}
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "", err
	}
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		for i, attr := range node.Attr {
			if attr.Key == "href" || attr.Key == "src" {
				if destination := markdownDestination(attr.Val, base); destination != "" {
					node.Attr[i].Val = destination
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	body := findPublicElement(doc, "body")
	var b strings.Builder
	if body != nil {
		for child := body.FirstChild; child != nil; child = child.NextSibling {
			if err := html.Render(&b, child); err != nil {
				return "", err
			}
		}
	}
	return b.String(), nil
}

func markdownPath(canonical string) string {
	if strings.HasSuffix(canonical, "/") {
		return canonical + "index.md"
	}
	return canonical + ".md"
}

func (st *staticSite) discoveryHead(rel string) string {
	canonical := canonicalHTMLPath(filepath.ToSlash(rel))
	language := "en"
	feed := "/rss.xml"
	if strings.HasPrefix(canonical, "/vi/") {
		language = "vi"
		feed = "/vi/rss.xml"
	}
	site := htmlAttr(st.s.siteDomain())
	return fmt.Sprintf(`<link rel="alternate" type="application/rss+xml" title="ProxVN Blog (%s)" href="%s"><link rel="alternate" type="text/markdown" href="%s"><link rel="help" type="text/plain" href="/llms.txt"><link rel="api-catalog" href="/.well-known/api-catalog"><link rel="ai-catalog" href="/.well-known/ai-catalog.json"><meta name="agent:endpoint" content="https://%s/.well-known/search?q={query}"><meta name="agent:method" content="GET"><meta name="agent:documentation" content="https://%s/docs/"><meta name="agent:instructions" content="Query /.well-known/search?q= for documentation, or send Accept: text/markdown on any public page.">`, language, htmlAttr(feed), htmlAttr(markdownPath(canonical)), site, site)
}

func (st *staticSite) llms(w http.ResponseWriter, r *http.Request) {
	st.serveCachedGenerated(w, r, "discovery:llms", "text/plain; charset=utf-8", "public, max-age=60, must-revalidate", func() (string, int, string, error) {
		base := "https://" + st.s.siteDomain()
		var b strings.Builder
		b.WriteString("# ProxVN\n\n> ProxVN shares local HTTP, TCP and UDP services through a relay and provides file sharing.\n\n")
		b.WriteString("Public documentation and published articles are available as HTML and Markdown. English pages use /; Vietnamese pages use /vi/.\n\n")
		fmt.Fprintf(&b, "## Discovery\n\n- [Sitemap](%[1]s/sitemap.xml): Public canonical HTML pages.\n- [English RSS](%[1]s/rss.xml): Published English articles.\n- [Vietnamese RSS](%[1]s/vi/rss.xml): Published Vietnamese articles.\n- [Documentation MCP server card](%[1]s/mcp/server-card): Public read-only search tools over Streamable HTTP at /mcp.\n- [auth.md](%[1]s/auth.md): Public access and native account/API-key authentication instructions.\n\n", base)
		posts, err := st.blogSummaries()
		if err != nil {
			return "", http.StatusServiceUnavailable, "Content index temporarily unavailable", err
		}
		postTitles := make(map[string]string, len(posts))
		for _, post := range posts {
			if post.Status == "published" {
				postTitles[blogPostPath(post)] = post.Title
			}
		}
		groups := []struct {
			title string
			match func(string) bool
		}{
			{"English documentation", func(p string) bool { return strings.HasPrefix(p, "/docs/") }},
			{"Tài liệu tiếng Việt", func(p string) bool { return strings.HasPrefix(p, "/vi/docs/") }},
			{"Published articles / Bài đã xuất bản", func(p string) bool { return isBlogPath(p) }},
			{"Other public pages", func(p string) bool {
				return !strings.HasPrefix(p, "/docs/") && !strings.HasPrefix(p, "/vi/docs/") && !isBlogPath(p)
			}},
		}
		pages := st.sitemapPages()
		for _, group := range groups {
			fmt.Fprintf(&b, "## %s\n\n", group.title)
			for _, pg := range pages {
				if !group.match(pg.loc) {
					continue
				}
				title := postTitles[pg.loc]
				if title == "" {
					title = st.publicPageTitle(pg.loc)
				}
				fmt.Fprintf(&b, "- [%s](%s%s) ([HTML](%s%s))\n", markdownLabel(title), base, markdownPath(pg.loc), base, pg.loc)
			}
			b.WriteString("\n")
		}
		return b.String(), http.StatusOK, "", nil
	})
}

func isBlogPath(p string) bool {
	return strings.HasPrefix(p, "/blog/") || strings.HasPrefix(p, "/vi/blog/")
}

func markdownLabel(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]").Replace(s)
}

func (st *staticSite) publicPageTitle(p string) string {
	file, info, ok := st.resolve(p)
	if !ok {
		return p
	}
	cf, err := st.load(file, info)
	if err != nil {
		return p
	}
	doc, err := html.Parse(strings.NewReader(string(cf.raw)))
	if err != nil {
		return p
	}
	if heading := findPublicElement(doc, "h1"); heading != nil {
		return strings.TrimSpace(nodeText(heading))
	}
	if title := findPublicElement(doc, "title"); title != nil {
		return strings.TrimSpace(nodeText(title))
	}
	return p
}

func (st *staticSite) staticMarkdown(w http.ResponseWriter, r *http.Request) bool {
	p := r.URL.Path
	if !strings.HasSuffix(p, ".md") {
		return false
	}
	canonical := strings.TrimSuffix(p, ".md")
	if strings.HasSuffix(canonical, "/index") {
		canonical = strings.TrimSuffix(canonical, "index")
	}
	file, info, ok := st.resolve(canonical)
	if !ok || strings.ToLower(filepath.Ext(file)) != ".html" {
		return false
	}
	rel, err := filepath.Rel(st.root, file)
	if err != nil || strings.HasPrefix(filepath.ToSlash(rel), "console/") || filepath.Base(file) == "404.html" {
		return false
	}
	canonical = canonicalHTMLPath(filepath.ToSlash(rel))
	// Database-managed blog paths are served by the blog renderer, including
	// misses. Never fall back to a stale static Markdown copy.
	if st.s.db != nil && isBlogPath(canonical) {
		return false
	}
	return st.serveStaticPublicMarkdown(w, r, canonical, file, info, true)
}

func (st *staticSite) serveStaticPublicMarkdown(w http.ResponseWriter, r *http.Request, canonical, file string, info os.FileInfo, explicitMD bool) bool {
	cf, err := st.load(file, info)
	if err != nil {
		if explicitMD {
			http.Error(w, "Content temporarily unavailable", http.StatusInternalServerError)
			return true
		}
		return false
	}
	doc, err := html.Parse(strings.NewReader(string(cf.raw)))
	if err != nil || publicDocumentNoindex(doc) {
		return false
	}
	if explicitMD {
		if expected := markdownPath(canonical); r.URL.Path != expected {
			if r.URL.RawQuery != "" {
				expected += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, expected, http.StatusMovedPermanently) // #nosec G710 -- root-relative Markdown path of a validated local HTML file; only the request query suffix is preserved.
			return true
		}
	}
	base := "https://" + st.s.siteDomain() + canonical
	body, err := publicMarkdownFromHTML(string(cf.raw), base)
	if err != nil {
		if explicitMD {
			http.Error(w, "Content temporarily unavailable", http.StatusInternalServerError)
			return true
		}
		return false
	}
	setMarkdownHeaders(w, st.s.siteDomain(), canonical)
	serveGenerated(w, r, "text/markdown; charset=utf-8", "public, no-cache", markdownAgentFrontMatter(st.s.siteDomain())+body)
	return true
}

func publicDocumentNoindex(doc *html.Node) bool {
	if doc == nil {
		return true
	}
	if doc.Type == html.ElementNode && doc.Data == "meta" && strings.EqualFold(nodeAttr(doc, "name"), "robots") && strings.Contains(strings.ToLower(nodeAttr(doc, "content")), "noindex") {
		return true
	}
	for child := doc.FirstChild; child != nil; child = child.NextSibling {
		if publicDocumentNoindex(child) {
			return true
		}
	}
	return false
}

// publicMarkdownFromHTML keeps the article/main content, code, lists, tables
// and destinations, without navigation, ads, controls or executable content.
func publicMarkdownFromHTML(source, baseURL string) (string, error) {
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "", err
	}
	content := findPublicElement(doc, "article")
	if content == nil {
		content = findPublicElement(doc, "main")
	}
	if content == nil {
		content = doc
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if findPublicElement(content, "h1") == nil {
		if title := findPublicElement(doc, "title"); title != nil {
			fmt.Fprintf(&b, "# %s\n\n", strings.TrimSpace(nodeText(title)))
		}
	}
	fmt.Fprintf(&b, "Source: %s\n\n", baseURL)
	b.WriteString(renderPublicMarkdown(content, base, 0))
	lines := strings.Split(strings.ReplaceAll(b.String(), "\r\n", "\n"), "\n")
	var cleaned []string
	empty := false
	activeFence := ""
	for _, line := range lines {
		if strings.HasPrefix(line, "```") && strings.Trim(line, "`") == "" {
			if activeFence == "" {
				activeFence = line
			} else if line == activeFence {
				activeFence = ""
			}
		}
		line = strings.TrimRight(line, " \t")
		if activeFence == "" && line == "" {
			if empty {
				continue
			}
			empty = true
		} else {
			empty = false
		}
		cleaned = append(cleaned, line)
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n")) + "\n", nil
}

func nodeAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func findPublicElement(node *html.Node, tag string) *html.Node {
	if node == nil {
		return nil
	}
	if node.Type == html.ElementNode && node.Data == tag {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findPublicElement(child, tag); found != nil {
			return found
		}
	}
	return nil
}

func skipPublicMarkdown(node *html.Node) bool {
	if node.Type != html.ElementNode {
		return false
	}
	switch node.Data {
	case "head", "script", "style", "noscript", "template", "nav", "header", "footer", "aside", "svg", "button", "input", "select", "textarea", "form":
		return true
	}
	for _, attr := range node.Attr {
		if attr.Key == "hidden" || (attr.Key == "aria-hidden" && attr.Val == "true") {
			return true
		}
	}
	for _, class := range strings.Fields(nodeAttr(node, "class")) {
		switch class {
		case "ad-slot", "sponsor", "announce", "breadcrumb":
			return true
		}
	}
	return false
}

func nodeText(node *html.Node) string {
	if node == nil || skipPublicMarkdown(node) {
		return ""
	}
	if node.Type == html.TextNode {
		return node.Data
	}
	var b strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		b.WriteString(nodeText(child))
	}
	return b.String()
}

func markdownDestination(raw string, base *url.URL) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || raw == "" {
		return ""
	}
	u = base.ResolveReference(u)
	if (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "mailto") || u.User != nil {
		return ""
	}
	return strings.NewReplacer("(", "%28", ")", "%29", " ", "%20", "\n", "", "\r", "").Replace(u.String())
}

func renderPublicMarkdown(node *html.Node, base *url.URL, depth int) string {
	if node == nil || skipPublicMarkdown(node) {
		return ""
	}
	if node.Type == html.TextNode {
		// HTML collapses ordinary whitespace; code blocks take a separate path.
		t := strings.Join(strings.Fields(node.Data), " ")
		if t == "" {
			if strings.ContainsAny(node.Data, " \t\n\r") {
				return " "
			}
			return ""
		}
		if len(node.Data) > 0 && strings.ContainsRune(" \t\n\r", rune(node.Data[0])) {
			t = " " + t
		}
		if len(node.Data) > 0 && strings.ContainsRune(" \t\n\r", rune(node.Data[len(node.Data)-1])) {
			t += " "
		}
		return t
	}
	children := func() string {
		var b strings.Builder
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			b.WriteString(renderPublicMarkdown(child, base, depth))
		}
		return b.String()
	}
	switch node.Data {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return "\n\n" + strings.Repeat("#", int(node.Data[1]-'0')) + " " + strings.TrimSpace(children()) + "\n\n"
	case "p", "div", "section", "article", "main", "details", "summary":
		return "\n\n" + strings.TrimSpace(children()) + "\n\n"
	case "br":
		return "\n"
	case "hr":
		return "\n\n---\n\n"
	case "pre":
		text := strings.Trim(nodeText(node), "\n\r")
		fence := "```"
		for strings.Contains(text, fence) {
			fence += "`"
		}
		return "\n\n" + fence + "\n" + text + "\n" + fence + "\n\n"
	case "code":
		text := strings.TrimSpace(nodeText(node))
		fence := "`"
		for strings.Contains(text, fence) {
			fence += "`"
		}
		return fence + " " + text + " " + fence
	case "b", "strong":
		return "**" + strings.TrimSpace(children()) + "**"
	case "i", "em":
		return "*" + strings.TrimSpace(children()) + "*"
	case "a":
		label := strings.TrimSpace(children())
		if dest := markdownDestination(nodeAttr(node, "href"), base); dest != "" {
			return "[" + label + "](" + dest + ")"
		}
		return label
	case "img":
		if dest := markdownDestination(nodeAttr(node, "src"), base); dest != "" {
			return "![" + markdownLabel(nodeAttr(node, "alt")) + "](" + dest + ")"
		}
		return ""
	case "ul", "ol":
		var b strings.Builder
		b.WriteString("\n\n")
		index := 0
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != html.ElementNode || child.Data != "li" {
				continue
			}
			index++
			prefix := "- "
			if node.Data == "ol" {
				prefix = fmt.Sprintf("%d. ", index)
			}
			item := strings.TrimSpace(renderPublicMarkdown(child, base, depth+1))
			indent := strings.Repeat("  ", depth)
			item = strings.ReplaceAll(item, "\n", "\n"+indent+"  ")
			b.WriteString(indent + prefix + item + "\n")
		}
		b.WriteString("\n")
		return b.String()
	case "blockquote":
		return "\n\n> " + strings.ReplaceAll(strings.TrimSpace(children()), "\n", "\n> ") + "\n\n"
	case "table":
		var rows [][]string
		var readRows func(*html.Node)
		readRows = func(n *html.Node) {
			if n.Type == html.ElementNode && n.Data == "tr" {
				var cells []string
				for cell := n.FirstChild; cell != nil; cell = cell.NextSibling {
					if cell.Type == html.ElementNode && (cell.Data == "td" || cell.Data == "th") {
						value := strings.Join(strings.Fields(renderPublicMarkdown(cell, base, depth)), " ")
						cells = append(cells, strings.ReplaceAll(value, "|", "\\|"))
					}
				}
				if len(cells) > 0 {
					rows = append(rows, cells)
				}
				return
			}
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				readRows(child)
			}
		}
		readRows(node)
		var b strings.Builder
		b.WriteString("\n\n")
		for i, row := range rows {
			b.WriteString("| " + strings.Join(row, " | ") + " |\n")
			if i == 0 {
				b.WriteString("|" + strings.Repeat(" --- |", len(row)) + "\n")
			}
		}
		b.WriteString("\n")
		return b.String()
	}
	return children()
}

func (st *staticSite) appendBlogSitemap(pages []sitemapPage) []sitemapPage {
	if st.s.db == nil {
		return pages
	}
	indices := make(map[string]time.Time, 2)
	for _, pg := range pages {
		if pg.loc == "/blog/" || pg.loc == "/vi/blog/" {
			indices[pg.loc] = pg.mod
		}
	}
	filtered := pages[:0]
	for _, pg := range pages {
		if !isBlogPath(pg.loc) {
			filtered = append(filtered, pg)
		}
	}
	posts, _ := st.blogSummaries()
	for _, post := range posts {
		if post.Status != "published" {
			continue
		}
		loc := blogPostPath(post)
		filtered = append(filtered, sitemapPage{loc: loc, mod: post.UpdatedAt, pri: "0.8"})
		listing := path.Dir(loc) + "/"
		if post.UpdatedAt.After(indices[listing]) {
			indices[listing] = post.UpdatedAt
		}
	}
	for _, listing := range []string{"/blog/", "/vi/blog/"} {
		filtered = append(filtered, sitemapPage{loc: listing, mod: indices[listing], pri: "0.9"})
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].loc < filtered[j].loc })
	return filtered
}
