package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"proxvn/backend/internal/tunnel"
)

type agentSkillSpec struct {
	Name        string
	Description string
	Body        func(site, tunnelHost string) string
}

var agentSkills = []agentSkillSpec{
	{
		Name:        "proxvn-cli",
		Description: "Install and run the ProxVN CLI to expose local HTTP, TCP, UDP services or share folders over HTTPS.",
		Body: func(site, tunnelHost string) string {
			return fmt.Sprintf(`---
name: proxvn-cli
description: Install and run the ProxVN CLI to expose local HTTP, TCP, UDP services or share folders over HTTPS.
---

# ProxVN CLI Skill

Use ProxVN when you need a public HTTPS, TCP, or UDP address forwarding to a service running on localhost.

## Install

Linux / macOS / Termux:

`+"```sh"+`
curl -fsSL https://%s/install.sh | sh
`+"```"+`

Windows PowerShell:

`+"```powershell"+`
irm https://%s/install.ps1 | iex
`+"```"+`

## Common Commands

- Share a local web server on port 3000 over HTTPS: `+"`proxvn http 3000`"+`
- Expose a local TCP service on port 22: `+"`proxvn tcp 22`"+`
- Expose a local UDP game server on port 19132: `+"`proxvn udp 19132`"+`
- Share a local folder with generated password: `+"`proxvn share ./public`"+`
- Attach your account API key: `+"`proxvn login YOUR_API_KEY`"+`

## References

- Docs: https://%s/docs/client
- Release manifest: https://%s/bin/releases/stable.json
`, site, site, site, site)
		},
	},
	{
		Name:        "proxvn-ssh",
		Description: "Open zero-install HTTP, TCP, or TLS tunnels to localhost using the standard OpenSSH client.",
		Body: func(site, tunnelHost string) string {
			return fmt.Sprintf(`---
name: proxvn-ssh
description: Open zero-install HTTP, TCP, or TLS tunnels to localhost using the standard OpenSSH client.
---

# ProxVN SSH Tunnel Skill

Open a public tunnel without installing the ProxVN binary using stock OpenSSH.

## Commands

- Anonymous HTTP tunnel (port 443): `+"`ssh -p 443 -R0:localhost:3000 %s`"+`
- Authenticated HTTP tunnel with custom subdomain: `+"`ssh -p 443 -R myapp:80:localhost:3000 YOUR_API_KEY@%s`"+`
- Authenticated TCP tunnel: `+"`ssh -p 443 -R0:localhost:22 tcp+YOUR_API_KEY@%s`"+`
- Local request inspector tunnel: add `+"`-L4300:localhost:4300`"+`

## References

- SSH Docs: https://%s/docs/ssh
- Markdown Docs Index: https://%s/llms.txt
`, tunnelHost, tunnelHost, tunnelHost, site, site)
		},
	},
}

// acceptsMarkdown returns true only when the client explicitly includes
// text/markdown in its Accept header with a positive quality value.
func acceptsMarkdown(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	if accept == "" {
		return false
	}
	for _, part := range strings.Split(accept, ",") {
		media, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(media), "text/markdown") {
			continue
		}
		if q := acceptQuality(params); q > 0 {
			return true
		}
		return false
	}
	return false
}

func acceptQuality(params string) float64 {
	for _, param := range strings.Split(params, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(param), "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), "q") {
			q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil {
				return 1
			}
			return q
		}
	}
	return 1
}

func approxMarkdownTokens(byteLen int) int {
	n := (byteLen + 3) / 4
	if n < 1 {
		return 1
	}
	return n
}

func setAgentLinkHeaders(w http.ResponseWriter, canonicalPath string) {
	w.Header().Set("Link", fmt.Sprintf(
		`</.well-known/api-catalog>; rel="api-catalog", </docs/>; rel="service-doc", </llms.txt>; rel="help"; type="text/plain", </auth.md>; rel="help"; type="text/markdown", </mcp/server-card>; rel="service-desc"; type="application/mcp-server-card+json", </sitemap.xml>; rel="sitemap"; type="application/xml", <%s>; rel="alternate"; type="text/markdown"`,
		markdownPath(canonicalPath),
	))
}

func setMarkdownHeaders(w http.ResponseWriter, site, canonical string) {
	w.Header().Set("Link", fmt.Sprintf(`<https://%s%s>; rel="canonical"`, site, canonical))
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Vary", "Accept")
}

func addVaryHeader(h http.Header, token string) {
	for _, existing := range h.Values("Vary") {
		for _, part := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return
			}
		}
	}
	h.Add("Vary", token)
}

func (st *staticSite) serveAgentReady(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/auth.md":
		st.serveAgentAuth(w, r)
		return true
	case "/.well-known/api-catalog":
		st.serveAPICatalog(w, r)
		return true
	case "/openapi.json":
		st.serveOpenAPI(w, r)
		return true
	case "/.well-known/ai-catalog.json":
		st.serveARDCatalog(w, r)
		return true
	case "/.well-known/poppy.json":
		st.servePoppyManifest(w, r)
		return true
	case "/.well-known/agent-skills/index.json", "/.well-known/skills/index.json":
		st.serveAgentSkillsIndex(w, r)
		return true
	case "/.well-known/search":
		st.serveAgentSearch(w, r)
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/.well-known/agent-skills/") && strings.HasSuffix(r.URL.Path, "/SKILL.md") {
		name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/.well-known/agent-skills/"), "/SKILL.md")
		return st.serveAgentSkillDoc(w, r, name)
	}
	return false
}

func writeJSONDocument(w http.ResponseWriter, r *http.Request, ctype, cacheCtl string, payload any) {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		http.Error(w, "Document unavailable", http.StatusInternalServerError)
		return
	}
	serveGenerated(w, r, ctype, cacheCtl, string(raw)+"\n")
}

func (st *staticSite) serveAPICatalog(w http.ResponseWriter, r *http.Request) {
	base := "https://" + st.s.siteDomain()
	payload := map[string]any{
		"linkset": []map[string]any{
			{
				"anchor": base + "/api/public/",
				"service-desc": []map[string]string{
					{"href": base + "/openapi.json", "type": "application/openapi+json"},
				},
				"service-doc": []map[string]string{
					{"href": base + "/docs/", "type": "text/html"},
				},
				"status": []map[string]string{
					{"href": base + "/health", "type": "application/json"},
				},
			},
		},
	}
	writeJSONDocument(w, r, "application/linkset+json; charset=utf-8", "public, max-age=300", payload)
}

func (st *staticSite) serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	base := "https://" + st.s.siteDomain()
	payload := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "ProxVN Public API",
			"version":     tunnel.Version,
			"description": "Public health, status, client discovery, and release manifest endpoints for ProxVN.",
		},
		"servers": []map[string]string{
			{"url": base},
		},
		"security": []any{},
		"paths": map[string]any{
			"/health": map[string]any{
				"get": map[string]any{
					"operationId": "getHealth",
					"summary":     "Service health check",
					"responses":   map[string]any{"200": map[string]any{"description": "Service is healthy"}},
				},
			},
			"/api/public/stats": map[string]any{
				"get": map[string]any{
					"operationId": "getPublicStats",
					"summary":     "Public server readiness and availability",
					"responses":   map[string]any{"200": map[string]any{"description": "Service readiness JSON"}},
				},
			},
			"/api/public/site": map[string]any{
				"get": map[string]any{
					"operationId": "getPublicSiteConfig",
					"summary":     "Public site limits, policies, and announcements",
					"responses":   map[string]any{"200": map[string]any{"description": "Public site configuration JSON"}},
				},
			},
			"/api/public/connection": map[string]any{
				"get": map[string]any{
					"operationId": "getConnectionDiscovery",
					"summary":     "Relay endpoint and TLS certificate pin discovery for ProxVN clients",
					"responses":   map[string]any{"200": map[string]any{"description": "Tunnel connection discovery JSON"}},
				},
			},
			"/bin/releases/stable.json": map[string]any{
				"get": map[string]any{
					"operationId": "getStableRelease",
					"summary":     "Current stable client and server binary release manifest with SHA-256 digests",
					"responses":   map[string]any{"200": map[string]any{"description": "Release manifest JSON"}},
				},
			},
		},
	}
	writeJSONDocument(w, r, "application/openapi+json; charset=utf-8", "public, max-age=300", payload)
}

func markdownAgentFrontMatter(site string) string {
	return fmt.Sprintf(`---
agent:
  instructions: "Use this search API to find relevant content across this site with keywords or natural-language queries, instead of crawling individual pages. Results are returned in Markdown."
  endpoint: "https://%s/.well-known/search?q={query}"
  method: "GET"
  documentation: "https://%s/docs/"
---

`, site, site)
}

func (st *staticSite) servePoppyManifest(w http.ResponseWriter, r *http.Request) {
	site := st.s.siteDomain()
	payload := map[string]any{
		"protocol_version": "0.1",
		"organization": map[string]string{
			"name":   "ProxVN",
			"domain": site,
		},
		"web": map[string]any{},
	}
	writeJSONDocument(w, r, "application/json; charset=utf-8", "public, max-age=300", payload)
}

func (st *staticSite) serveARDCatalog(w http.ResponseWriter, r *http.Request) {
	site := st.s.siteDomain()
	base := "https://" + site
	w.Header().Set("Access-Control-Allow-Origin", "*")
	payload := map[string]any{
		"specVersion": "1.0",
		"host": map[string]string{
			"displayName": "ProxVN",
			"identifier":  "did:web:" + site,
		},
		"entries": []map[string]any{
			{
				"identifier":  "urn:air:" + site + ":docs:guide",
				"displayName": "ProxVN Documentation Index (llms.txt)",
				"type":        "text/plain",
				"url":         base + "/llms.txt",
				"representativeQueries": []string{
					"How do I expose localhost with ProxVN?",
					"ProxVN client HTTP TCP UDP installation guide",
				},
			},
			{
				"identifier":  "urn:air:" + site + ":api:public",
				"displayName": "ProxVN Public OpenAPI Specification",
				"type":        "application/openapi+json",
				"url":         base + "/openapi.json",
				"representativeQueries": []string{
					"ProxVN public API endpoints and release manifest",
					"ProxVN tunnel connection discovery endpoint",
				},
			},
			{
				"identifier":  "urn:air:" + site + ":search:site",
				"displayName": "ProxVN Documentation Search",
				"type":        "text/markdown",
				"url":         base + "/.well-known/search",
				"representativeQueries": []string{
					"Search ProxVN tutorials and SSH tunneling docs",
					"Find ProxVN self-host installation documentation",
				},
			},
			{
				"identifier":  "urn:air:" + site + ":skills:index",
				"displayName": "ProxVN Agent Skills Index",
				"type":        "application/json",
				"url":         base + "/.well-known/agent-skills/index.json",
				"representativeQueries": []string{
					"ProxVN CLI skill for AI coding agents",
					"OpenSSH tunneling skill for ProxVN",
				},
			},
			{
				"identifier":  "urn:air:" + site + ":mcp:documentation",
				"displayName": "ProxVN Documentation MCP Server",
				"type":        "application/mcp-server-card+json",
				"url":         base + "/mcp/server-card",
				"representativeQueries": []string{
					"Search ProxVN documentation through MCP",
					"Connect to the public read-only ProxVN MCP server",
				},
			},
		},
	}
	writeJSONDocument(w, r, "application/json; charset=utf-8", "public, max-age=300", payload)
}

func (st *staticSite) serveAgentSkillsIndex(w http.ResponseWriter, r *http.Request) {
	site := st.s.siteDomain()
	tunnelHost := st.s.tunnelHost()
	base := "https://" + site
	entries := make([]map[string]string, 0, len(agentSkills))
	for _, skill := range agentSkills {
		body := skill.Body(site, tunnelHost)
		sum := sha256.Sum256([]byte(body))
		entries = append(entries, map[string]string{
			"name":        skill.Name,
			"type":        "skill-md",
			"description": skill.Description,
			"url":         base + "/.well-known/agent-skills/" + skill.Name + "/SKILL.md",
			"digest":      "sha256:" + hex.EncodeToString(sum[:]),
		})
	}
	payload := map[string]any{
		"$schema": "https://schemas.agentskills.io/discovery/0.2.0/schema.json",
		"skills":  entries,
	}
	writeJSONDocument(w, r, "application/json; charset=utf-8", "public, max-age=300", payload)
}

func (st *staticSite) serveAgentSkillDoc(w http.ResponseWriter, r *http.Request, name string) bool {
	site := st.s.siteDomain()
	tunnelHost := st.s.tunnelHost()
	for _, skill := range agentSkills {
		if skill.Name != name {
			continue
		}
		body := skill.Body(site, tunnelHost)
		serveGenerated(w, r, "text/markdown; charset=utf-8", "public, max-age=300", body)
		return true
	}
	return false
}

type agentSearchItem struct {
	Title string
	Path  string
	Desc  string
	Score int
}

func (st *staticSite) publicPageMeta(p string) (title, desc string) {
	file, info, ok := st.resolve(p)
	if !ok {
		return p, ""
	}
	cf, err := st.load(file, info)
	if err != nil {
		return p, ""
	}
	doc, err := html.Parse(strings.NewReader(string(cf.raw)))
	if err != nil {
		return p, ""
	}
	if h := findPublicElement(doc, "h1"); h != nil {
		title = strings.TrimSpace(nodeText(h))
	}
	if title == "" {
		if t := findPublicElement(doc, "title"); t != nil {
			title = strings.TrimSpace(nodeText(t))
		}
	}
	var findDesc func(*html.Node)
	findDesc = func(n *html.Node) {
		if n == nil || desc != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "meta" && strings.EqualFold(nodeAttr(n, "name"), "description") {
			desc = strings.TrimSpace(nodeAttr(n, "content"))
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findDesc(c)
		}
	}
	findDesc(doc)
	if title == "" {
		title = p
	}
	return title, desc
}

func (st *staticSite) serveAgentSearch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Accept-Query", "q")
	serveGenerated(w, r, "text/markdown; charset=utf-8", "public, max-age=60", st.agentSearchMarkdown(r.URL.Query().Get("q")))
}

// The public search API and MCP tool share the same published-only index.
func (st *staticSite) agentSearchMarkdown(rawQ string) string {
	rawQ = strings.TrimSpace(rawQ)
	if len([]rune(rawQ)) > 120 {
		rawQ = string([]rune(rawQ)[:120])
	}
	qLower := strings.ToLower(rawQ)
	terms := strings.Fields(qLower)
	base := "https://" + st.s.siteDomain()

	seen := make(map[string]bool)
	var items []agentSearchItem
	add := func(title, loc, desc string) {
		if seen[loc] {
			return
		}
		seen[loc] = true
		score := 1
		if len(terms) > 0 {
			score = 0
			tl := strings.ToLower(title)
			pl := strings.ToLower(loc)
			dl := strings.ToLower(desc)
			for _, term := range terms {
				if strings.Contains(tl, term) {
					score += 4
				}
				if strings.Contains(pl, term) {
					score += 3
				}
				if strings.Contains(dl, term) {
					score += 2
				}
			}
		}
		if score > 0 {
			items = append(items, agentSearchItem{Title: title, Path: loc, Desc: desc, Score: score})
		}
	}

	if st.s.db != nil {
		if posts, err := st.blogSummaries(); err == nil {
			for _, post := range posts {
				if post.Status == "published" {
					add(post.Title, blogPostPath(post), post.Description)
				}
			}
		}
	}
	for _, pg := range st.sitemapPages() {
		if isBlogPath(pg.loc) {
			continue
		}
		t, d := st.publicPageMeta(pg.loc)
		add(t, pg.loc, d)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		return items[i].Path < items[j].Path
	})
	if len(items) > 12 {
		items = items[:12]
	}

	heading := rawQ
	if heading == "" {
		heading = "all public guides"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Search results for: %s\n\n", strings.ReplaceAll(heading, "\n", " "))
	if len(items) == 0 {
		fmt.Fprintf(&b, "No matching pages found. Browse the full index at [%s/llms.txt](%s/llms.txt).\n", base, base)
	} else {
		for _, item := range items {
			fmt.Fprintf(&b, "- [%s](%s%s) ([Markdown](%s%s))", markdownLabel(item.Title), base, item.Path, base, markdownPath(item.Path))
			if item.Desc != "" {
				fmt.Fprintf(&b, ": %s", strings.Join(strings.Fields(item.Desc), " "))
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}
