package main

import (
	"path/filepath"
	"strings"

	"golang.org/x/net/html"
)

const blogChromeAltSentinel = "__PROXVN_BLOG_ALT_HREF__"

// blogChrome reuses the shipped public navigation and footer without changing
// the article template or the source file. Missing templates use the caller's
// small fallback, including deployments that do not ship the public frontend.
// Parsed header/footer templates are cached per loaded file so blog pages do
// not re-parse the index template HTML on every request.
func (st *staticSite) blogChrome(language, alternatePath string) (header, footer string, ok bool) {
	rel := "blog/index.html"
	otherLanguage := "vi"
	if language == "vi" {
		rel = "vi/blog/index.html"
		otherLanguage = "en"
	} else if language != "en" {
		return "", "", false
	}
	file := filepath.Join(st.root, filepath.FromSlash(rel))
	info, exists := regularFileWithin(st.root, file)
	if !exists {
		return "", "", false
	}
	cf, err := st.load(file, info)
	if err != nil {
		return "", "", false
	}
	st.loadMu.Lock()
	if cf.chromeParsed {
		ok, header, footer = cf.chromeOK, cf.chromeHeader, cf.chromeFooter
		st.loadMu.Unlock()
		if !ok {
			return "", "", false
		}
		return strings.ReplaceAll(header, blogChromeAltSentinel, htmlAttr(alternatePath)), footer, true
	}
	st.loadMu.Unlock()

	headerTpl, footerTpl, parsedOK := parseBlogChromeTemplate(string(cf.raw), otherLanguage)
	st.loadMu.Lock()
	cf.chromeParsed = true
	cf.chromeOK = parsedOK
	cf.chromeHeader = headerTpl
	cf.chromeFooter = footerTpl
	st.loadMu.Unlock()
	if !parsedOK {
		return "", "", false
	}
	return strings.ReplaceAll(headerTpl, blogChromeAltSentinel, htmlAttr(alternatePath)), footerTpl, true
}

func parseBlogChromeTemplate(source, otherLanguage string) (header, footer string, ok bool) {
	if strings.Contains(source, blogChromeAltSentinel) {
		return "", "", false
	}
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return "", "", false
	}
	headerNode := findBlogChromeElement(doc, "header", "site-header")
	footerNode := findBlogChromeElement(doc, "footer", "site-footer")
	if headerNode == nil || footerNode == nil {
		return "", "", false
	}
	var updateLanguageLinks func(*html.Node)
	updateLanguageLinks = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			isSwitch := strings.EqualFold(nodeAttr(node, "hreflang"), otherLanguage)
			for _, attr := range node.Attr {
				if attr.Key == "data-lang-switch" {
					isSwitch = true
				}
			}
			if isSwitch {
				found := false
				for i, attr := range node.Attr {
					if attr.Key == "href" {
						node.Attr[i].Val = blogChromeAltSentinel
						found = true
					}
				}
				if !found {
					node.Attr = append(node.Attr, html.Attribute{Key: "href", Val: blogChromeAltSentinel})
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			updateLanguageLinks(child)
		}
	}
	updateLanguageLinks(headerNode)
	var h, f strings.Builder
	if err := html.Render(&h, headerNode); err != nil {
		return "", "", false
	}
	if err := html.Render(&f, footerNode); err != nil {
		return "", "", false
	}
	return h.String(), f.String(), true
}

func findBlogChromeElement(node *html.Node, tag, class string) *html.Node {
	if node.Type == html.ElementNode && node.Data == tag {
		for _, candidate := range strings.Fields(nodeAttr(node, "class")) {
			if candidate == class {
				return node
			}
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findBlogChromeElement(child, tag, class); found != nil {
			return found
		}
	}
	return nil
}
