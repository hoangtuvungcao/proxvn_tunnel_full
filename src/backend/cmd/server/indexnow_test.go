package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"proxvn/backend/internal/database"
)

type indexNowRoundTripper func(*http.Request) (*http.Response, error)

func (fn indexNowRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestIndexNowSkipsUnchangedPagesButDetectsSameDayEdits(t *testing.T) {
	st := newTestStaticSite(t)
	writeStaticFixture(t, st, "index.html", "<html><head></head></html>")
	writeStaticFixture(t, st, "docs/a b.html", "<html><head></head></html>")
	file := filepath.Join(st.root, "index.html")
	when := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, when, when); err != nil {
		t.Fatal(err)
	}
	requests := 0
	client := &http.Client{Transport: indexNowRoundTripper(func(r *http.Request) (*http.Response, error) {
		requests++
		var payload struct {
			Key     string   `json:"key"`
			URLList []string `json:"urlList"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if !indexNowKeyRE.MatchString(payload.Key) || !strings.Contains(strings.Join(payload.URLList, "\n"), "/docs/a%20b") {
			t.Fatalf("invalid IndexNow payload: %+v", payload)
		}
		// An admin edit during the HTTP request must survive bookkeeping.
		if err := siteStore.update(func(v *siteSettings) error {
			v.ContactEmail = "edited@example.com"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: http.StatusAccepted, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})}
	if n, status, err := st.s.submitIndexNowWithClient(client, false); err != nil || n != 2 || status != http.StatusAccepted {
		t.Fatalf("first submit = %d %d %v", n, status, err)
	}
	if got := siteStore.get(); got.ContactEmail != "edited@example.com" || got.IndexNowLast == "" || got.IndexNowKey == "" {
		t.Fatalf("submission lost metadata or admin edit: %+v", got)
	}
	if n, status, err := st.s.submitIndexNowWithClient(client, false); err != nil || n != 0 || status != 0 || requests != 1 {
		t.Fatalf("unchanged pages resubmitted: %d %d %v requests=%d", n, status, err, requests)
	}
	later := when.Add(time.Hour)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
	if n, _, err := st.s.submitIndexNowWithClient(client, false); err != nil || n != 2 || requests != 2 {
		t.Fatalf("same-day content update missed: %d %v requests=%d", n, err, requests)
	}
}

func TestIndexNowRejectsNonpublicDomainsAndUnpersistedKeys(t *testing.T) {
	for _, site := range []string{"", "localhost", "127.0.0.1", "192.168.1.2", "[::1]", "test.local", "app.test", "app.invalid", "app.localhost", "https://example.com", "example.com/path"} {
		if publicSEODomain(site) {
			t.Errorf("accepted nonpublic SEO domain %q", site)
		}
	}
	st := newTestStaticSite(t)
	writeStaticFixture(t, st, "index.html", "<html><head></head></html>")
	db, err := database.NewDatabase(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	siteStore.db = db
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	called := false
	client := &http.Client{Transport: indexNowRoundTripper(func(r *http.Request) (*http.Response, error) {
		called = true
		return nil, io.ErrUnexpectedEOF
	})}
	if _, _, err := st.s.submitIndexNowWithClient(client, false); err == nil || !strings.Contains(err.Error(), "persist IndexNow key") || called {
		t.Fatalf("submitted a key that was not saved: err=%v called=%v", err, called)
	}
}
