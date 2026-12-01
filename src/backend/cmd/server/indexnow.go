package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// IndexNow (https://www.indexnow.org) lets the site tell Bing, Yandex, Seznam,
// Naver and others about new or changed pages immediately. The key is
// generated once and served at /<key>.txt as proof of ownership.

func (s *server) indexNowKey() (string, error) {
	if siteStore == nil {
		return "", fmt.Errorf("site settings are not initialized")
	}
	if key := siteStore.get().IndexNowKey; indexNowKeyRE.MatchString(key) {
		return key, nil
	}
	var key string
	err := siteStore.update(func(st *siteSettings) error {
		if !indexNowKeyRE.MatchString(st.IndexNowKey) {
			b := make([]byte, 16)
			if _, err := rand.Read(b); err != nil {
				return err
			}
			st.IndexNowKey = hex.EncodeToString(b)
		}
		key = st.IndexNowKey
		return nil
	})
	return key, err
}

var indexNowSubmitMu sync.Mutex

func publicSEODomain(site string) bool {
	site = strings.ToLower(site)
	if !adsDomainRE.MatchString(site) || net.ParseIP(site) != nil {
		return false
	}
	for _, suffix := range []string{".localhost", ".local", ".test", ".invalid", ".example"} {
		if strings.HasSuffix(site, suffix) {
			return false
		}
	}
	return true
}

// submitIndexNow sends every sitemap URL. Unless force is set it only submits
// when the set of pages (or their modification dates) changed since last time.
func (s *server) submitIndexNow(force bool) (int, int, error) {
	return s.submitIndexNowWithClient(&http.Client{Timeout: 20 * time.Second}, force)
}

func (s *server) submitIndexNowWithClient(client *http.Client, force bool) (int, int, error) {
	indexNowSubmitMu.Lock()
	defer indexNowSubmitMu.Unlock()
	site := s.siteDomain()
	if !publicSEODomain(site) || s.static == nil || siteStore == nil {
		return 0, 0, fmt.Errorf("site domain is not public")
	}
	pages := s.static.sitemapPages()
	if len(pages) == 0 {
		return 0, 0, fmt.Errorf("no public pages to submit")
	}
	urls := make([]string, 0, len(pages))
	h := sha256.New()
	for _, p := range pages {
		u := (&url.URL{Scheme: "https", Host: site, Path: p.loc}).String()
		urls = append(urls, u)
		fmt.Fprintf(h, "%s|%s\n", u, p.mod.UTC().Format(time.RFC3339Nano))
	}
	sort.Strings(urls)
	fp := hex.EncodeToString(h.Sum(nil))[:16]
	if !force && siteStore.get().IndexNowLast == fp {
		return 0, 0, nil
	}
	key, err := s.indexNowKey()
	if err != nil {
		return 0, 0, fmt.Errorf("persist IndexNow key: %w", err)
	}
	body, _ := json.Marshal(map[string]any{
		"host": site, "key": key, "keyLocation": "https://" + site + "/" + key + ".txt", "urlList": urls,
	})
	req, err := http.NewRequest(http.MethodPost, "https://api.indexnow.org/indexnow", bytes.NewReader(body))
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		return len(urls), resp.StatusCode, fmt.Errorf("IndexNow answered HTTP %d", resp.StatusCode)
	}
	if err := siteStore.update(func(st *siteSettings) error {
		st.IndexNowLast = fp
		return nil
	}); err != nil {
		return len(urls), resp.StatusCode, fmt.Errorf("persist IndexNow submission: %w", err)
	}
	log.Printf("[seo] IndexNow: submitted %d URLs (HTTP %d)", len(urls), resp.StatusCode)
	return len(urls), resp.StatusCode, nil
}

// autoIndexNow submits shortly after start-up when the site changed, so a
// deploy with new pages is announced to search engines without any action.
func (s *server) autoIndexNow() {
	time.Sleep(90 * time.Second)
	if s.shutdown.Load() {
		return
	}
	if _, _, err := s.submitIndexNow(false); err != nil && !strings.Contains(err.Error(), "not public") {
		log.Printf("[seo] IndexNow: %v", err)
	}
}
