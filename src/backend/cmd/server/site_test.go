package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
)

func TestSiteSettingsValidateAndNormalize(t *testing.T) {
	v := defaultSiteSettings()
	v.AdsEnabled = true
	v.AdsenseClient = " pub-1234567890123456 "
	v.AdSlots["home_mid"] = " 1234567890 "
	v.AnalyticsID = " g-ABC1234567 "
	v.ContactEmail = " support@example.com "
	v.DonateURL = " https://example.com/support "
	v.AdsTxt = "# seller\r\nexample.com, seller-1, DIRECT\r\n"
	if err := validateSiteSettings(&v); err != nil {
		t.Fatal(err)
	}
	if v.AdsenseClient != "ca-pub-1234567890123456" || v.AdSlots["home_mid"] != "1234567890" || v.AnalyticsID != "G-ABC1234567" || v.ContactEmail != "support@example.com" || v.DonateURL != "https://example.com/support" || strings.Contains(v.AdsTxt, "\r") {
		t.Fatalf("settings were not normalized: %+v", v)
	}
}

func TestSiteSettingsUpdateSerializesIndependentEdits(t *testing.T) {
	store := newSiteSettingsStore(nil)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := store.update(func(value *siteSettings) error {
				value.MaxTunnelsPerUser++
				return nil
			}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := store.get().MaxTunnelsPerUser; got != 30 {
		t.Fatalf("concurrent settings lost an edit: got %d, want 30", got)
	}
}

func TestSiteSettingsAPIRejectsMalformedDocumentsAndPreservesMetadata(t *testing.T) {
	previous := siteStore
	siteStore = newSiteSettingsStore(nil)
	t.Cleanup(func() { siteStore = previous })
	v := siteStore.get()
	v.IndexNowKey, v.IndexNowLast = "trusted-key-12345", "trusted-fingerprint"
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	(&server{cfg: &config.Config{}}).registerAdminRoutes(router.Group("/api/admin"))
	for i, body := range []string{"null", "[]", "{} {}", `{"ad_sense_client":"typo"}`, strings.Repeat(" ", 65537)} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/admin/site-settings", strings.NewReader(body)))
			if w.Code != http.StatusBadRequest {
				t.Fatalf("invalid document returned %d: %s", w.Code, w.Body.String())
			}
		})
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/admin/site-settings", strings.NewReader(`{"contact_email":"help@example.com","indexnow_key":"attacker-key-123","indexnow_last":"overwritten"}`)))
	got := siteStore.get()
	if w.Code != http.StatusOK || got.IndexNowKey != v.IndexNowKey || got.IndexNowLast != v.IndexNowLast || got.ContactEmail != "help@example.com" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("admin form altered internal metadata: %d %+v", w.Code, got)
	}
}

func TestSiteSettingsRejectUnsafeConfiguration(t *testing.T) {
	tests := []struct {
		name string
		edit func(*siteSettings)
	}{
		{"publisher length", func(v *siteSettings) { v.AdsenseClient = "ca-pub-123" }},
		{"publisher injection", func(v *siteSettings) { v.AdsenseClient = `ca-pub-1234567890123456"><script>` }},
		{"enabled without publisher", func(v *siteSettings) { v.AdsEnabled = true }},
		{"slot script", func(v *siteSettings) { v.AdSlots["home_mid"] = `<script>` }},
		{"unknown placement", func(v *siteSettings) { v.AdSlots["typo"] = "12345" }},
		{"analytics script", func(v *siteSettings) { v.AnalyticsID = `G-ABC<script>` }},
		{"verification tag", func(v *siteSettings) { v.GoogleVerification = `<meta name="google-site-verification">` }},
		{"javascript URL", func(v *siteSettings) { v.DonateURL = "javascript:alert(1)" }},
		{"relative URL", func(v *siteSettings) { v.Sponsor.URL = "//evil.example/path" }},
		{"credential URL", func(v *siteSettings) { v.Announcement.URL = "https://user:pass@example.com" }},
		{"email display name", func(v *siteSettings) { v.ContactEmail = "Support <support@example.com>" }},
		{"email header", func(v *siteSettings) { v.AbuseEmail = "support@example.com\r\nBcc:a@example.com" }},
		{"sponsor missing destination", func(v *siteSettings) { v.Sponsor.Active = true; v.Sponsor.Text = "Sponsor" }},
		{"announcement missing text", func(v *siteSettings) { v.Announcement.Active = true }},
		{"announcement level", func(v *siteSettings) { v.Announcement.Level = "<script>" }},
		{"negative tunnel limit", func(v *siteSettings) { v.MaxTunnelsPerUser = -1 }},
		{"negative domain limit", func(v *siteSettings) { v.MaxSubdomainsPerUser = -1 }},
		{"oversized idle period", func(v *siteSettings) { v.SubdomainIdleDays = 3651 }},
		{"oversized ads.txt", func(v *siteSettings) { v.AdsTxt = strings.Repeat("x", 32769) }},
		{"ads.txt control", func(v *siteSettings) { v.AdsTxt = "google.com, pub-123\x00" }},
		{"IndexNow path", func(v *siteSettings) { v.IndexNowKey = "../../secrets" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaultSiteSettings()
			tt.edit(&v)
			if err := validateSiteSettings(&v); err == nil {
				t.Fatal("unsafe setting was accepted")
			}
		})
	}
}

func TestSiteSettingsStoreOwnsMapAndRejectsWithoutMutation(t *testing.T) {
	st := newSiteSettingsStore(nil)
	v := defaultSiteSettings()
	v.AdSlots["home_mid"] = " 12345 "
	if err := st.set(v); err != nil {
		t.Fatal(err)
	}
	if v.AdSlots["home_mid"] != " 12345 " {
		t.Fatal("normalization mutated caller map")
	}
	v.AdSlots["home_mid"] = "99999"
	got := st.get()
	if got.AdSlots["home_mid"] != "12345" {
		t.Fatal("store retained caller map")
	}
	got.AdSlots["home_mid"] = "11111"
	if st.get().AdSlots["home_mid"] != "12345" {
		t.Fatal("get exposed internal map")
	}
	invalid := st.get()
	invalid.AdsEnabled = true
	if err := st.set(invalid); err == nil {
		t.Fatal("invalid update succeeded")
	}
	if st.get().AdsEnabled {
		t.Fatal("invalid update modified stored settings")
	}
}

func TestSiteSettingsMigrateMissingFieldsToDefaults(t *testing.T) {
	db, err := database.NewDatabase(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.SetSetting("site", map[string]any{"contact_email": "hello@example.com", "max_tunnels_per_user": 7}); err != nil {
		t.Fatal(err)
	}
	v := newSiteSettingsStore(db).get()
	if !v.AllowRegistration || v.MaxSubdomainsPerUser != 3 || v.SubdomainIdleDays != 90 || v.MaxTunnelsPerUser != 7 || v.ContactEmail != "hello@example.com" {
		t.Fatalf("existing settings lost defaults: %+v", v)
	}
}

func TestInvalidSiteSettingsReturnsBadRequest(t *testing.T) {
	previous := siteStore
	siteStore = newSiteSettingsStore(nil)
	t.Cleanup(func() { siteStore = previous })
	s := &server{cfg: &config.Config{}}
	r := gin.New()
	s.registerAdminRoutes(r.Group("/api/admin"))
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/admin/site-settings", strings.NewReader(`{"ads_enabled":true,"adsense_client":"ca-pub-invalid"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "AdSense") {
		t.Fatalf("invalid config response: %d %s", w.Code, w.Body.String())
	}
	if siteStore.get().AdsEnabled {
		t.Fatal("failed request changed settings")
	}
}

func TestSiteSettingsPartialUpdatePreservesInternalAndUnusedFields(t *testing.T) {
	previous := siteStore
	siteStore = newSiteSettingsStore(nil)
	t.Cleanup(func() { siteStore = previous })
	v := siteStore.get()
	v.IndexNowKey = "1234567890abcdef"
	v.AdSlots["docs_side"] = "2222222222"
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	s := &server{cfg: &config.Config{}}
	r := gin.New()
	s.registerAdminRoutes(r.Group("/api/admin"))
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/admin/site-settings", strings.NewReader(`{"contact_email":"hello@example.com","ad_slots":{"home_mid":"1111111111"}}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	got := siteStore.get()
	if w.Code != http.StatusOK || got.IndexNowKey != v.IndexNowKey || got.AdSlots["docs_side"] != "2222222222" || got.AdSlots["home_mid"] != "1111111111" || !got.AllowRegistration {
		t.Fatalf("partial save lost data: %d %+v", w.Code, got)
	}
}
