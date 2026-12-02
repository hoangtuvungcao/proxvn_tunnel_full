package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseChannelIsFreshAndVersionedDownloadsAreImmutable(t *testing.T) {
	st := newTestStaticSite(t)
	for _, tt := range []struct {
		path  string
		cache string
	}{
		{"releases/stable.json", "no-store"},
		{"SHA256SUMS-client.txt", "no-store"},
		{"releases/9.1.0/client/proxvn-linux-amd64", "public, max-age=31536000, immutable"},
		{"releases/9.1.0/manifest.json", "public, max-age=31536000, immutable"},
		{"client/proxvn-linux-amd64", "no-cache"}, // mutable name: must not outlive a release at a CDN
	} {
		file := filepath.Join(st.binDir, filepath.FromSlash(tt.path))
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("release fixture"), 0644); err != nil {
			t.Fatal(err)
		}
		for _, prefix := range []string{"/bin/", "/downloads/"} {
			w := serveStatic(st, http.MethodGet, prefix+tt.path)
			if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != tt.cache {
				t.Fatalf("%s%s: status=%d, cache=%q", prefix, tt.path, w.Code, w.Header().Get("Cache-Control"))
			}
		}
	}
}
