package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/auth"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/middleware"
	"proxvn/backend/internal/tunnel"
)

func privacyResponse(t *testing.T, router http.Handler, path, remote string, headers map[string]string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.RemoteAddr = remote
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s returned non-JSON: %d %q: %v", path, w.Code, w.Body.String(), err)
	}
	return w, body
}

func TestPublicStatsOnlyExposesAvailability(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	// No runtime metric dependencies are initialized: public status must not
	// need to inspect live tunnels, traffic, the control listener, or the DB.
	(&server{}).registerPublicSiteRoutes(router)
	w, got := privacyResponse(t, router, "/api/public/stats", "198.51.100.21:32100", nil)
	if w.Code != http.StatusOK || !reflect.DeepEqual(got, map[string]any{"online": true}) {
		t.Fatalf("public status exposed more than availability: %d %#v", w.Code, got)
	}
	if got := w.Header().Get("Cache-Control"); got != "public, max-age=15" {
		t.Fatalf("status Cache-Control = %q", got)
	}
}

func TestHealthKeepsRuntimeDetailsForDirectLocalMonitoring(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &server{runtimeStart: time.Now().Add(-time.Hour)}
	router := gin.New()
	router.TrustedPlatform = httpproxy.RealIPHeader
	_ = router.SetTrustedProxies(nil)
	router.GET("/health", s.serveHealth)
	tests := []struct {
		name    string
		remote  string
		headers map[string]string
		local   bool
	}{
		{name: "public IPv4", remote: "198.51.100.21:32100"},
		{name: "public IPv6", remote: "[2001:db8::12]:32100"},
		{name: "invalid peer", remote: "not-an-address"},
		{name: "direct IPv4 monitor", remote: "127.0.0.1:32100", local: true},
		{name: "direct IPv6 monitor", remote: "[::1]:32100", local: true},
		{name: "forged visitor", remote: "198.51.100.21:32100", headers: map[string]string{httpproxy.RealIPHeader: "127.0.0.1"}},
		{name: "front door visitor", remote: "127.0.0.1:32100", headers: map[string]string{httpproxy.RealIPHeader: "198.51.100.21"}},
		{name: "front door loopback visitor", remote: "127.0.0.1:32100", headers: map[string]string{httpproxy.RealIPHeader: "127.0.0.1"}},
		{name: "nginx real IP", remote: "127.0.0.1:32100", headers: map[string]string{"X-Real-IP": "198.51.100.21"}},
		{name: "nginx forwarded", remote: "127.0.0.1:32100", headers: map[string]string{"X-Forwarded-For": "198.51.100.21"}},
		{name: "scheme forwarding metadata", remote: "127.0.0.1:32100", headers: map[string]string{"X-Forwarded-Proto": "https"}},
		{name: "standard forwarded", remote: "127.0.0.1:32100", headers: map[string]string{"Forwarded": "for=198.51.100.21;proto=https"}},
		{name: "Cloudflare visitor", remote: "127.0.0.1:32100", headers: map[string]string{"CF-Connecting-IP": "198.51.100.21"}},
		{name: "empty forwarding metadata", remote: "127.0.0.1:32100", headers: map[string]string{"X-Forwarded-For": ""}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w, got := privacyResponse(t, router, "/health", tc.remote, tc.headers)
			if w.Code != http.StatusOK || got["status"] != "ok" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("health response changed: %d %#v headers=%v", w.Code, got, w.Header())
			}
			if !tc.local {
				if !reflect.DeepEqual(got, map[string]any{"status": "ok"}) {
					t.Fatalf("public health exposed monitoring data: %#v", got)
				}
				return
			}
			if len(got) != 3 || got["version"] != tunnel.Version {
				t.Fatalf("direct local monitoring lost version: %#v", got)
			}
			uptime, ok := got["uptime"].(float64)
			if !ok || uptime < 3599 || uptime > 3605 {
				t.Fatalf("direct local monitoring lost uptime: %#v", got)
			}
		})
	}
}

func TestPublicSiteExposesOnlyWebsitePolicyProjection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previous := siteStore
	siteStore = newSiteSettingsStore(nil)
	t.Cleanup(func() { siteStore = previous })
	t.Setenv("ALLOW_REGISTRATION", "false")
	t.Setenv("SMTP_PASSWORD", "private-smtp-fixture")
	v := defaultSiteSettings()
	v.AllowRegistration = false
	v.RequireEmailVerification = true
	v.MaxTunnelsPerUser = 7
	v.MaxSubdomainsPerUser = 0
	v.SubdomainIdleDays = 0
	v.IndexNowKey = "private-indexnow-fixture"
	v.IndexNowLast = "private-submission-fingerprint"
	v.GoogleVerification = "private-google-verification-fixture"
	v.BingVerification = "private-bing-verification-fixture"
	v.ContactEmail = "help@example.test"
	v.AbuseEmail = "abuse@example.test"
	v.DonateURL = "https://example.test/support"
	v.AnalyticsID = "G-ABC1234567"
	v.AdsEnabled = true
	v.AdsenseClient = "ca-pub-1234567890123456"
	v.AdSlots["home_mid"] = "12345"
	if err := siteStore.set(v); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	(&server{}).registerPublicSiteRoutes(router)
	w, got := privacyResponse(t, router, "/api/public/site", "198.51.100.21:32100", nil)
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("public site response: %d %s", w.Code, w.Body.String())
	}
	expectedKeys := map[string]bool{"sponsor": true, "announcement": true, "donate_url": true, "contact_email": true,
		"abuse_email": true, "analytics_id": true, "allow_registration": true, "limits": true, "ads": true}
	if len(got) != len(expectedKeys) {
		t.Fatalf("unexpected public website policy fields: %#v", got)
	}
	for key := range got {
		if !expectedKeys[key] {
			t.Fatalf("non-public setting exposed: %s", key)
		}
	}
	expectedLimits := map[string]any{"tunnels_per_account": float64(7), "reserved_names_per_account": float64(0), "reserved_name_idle_days": float64(0)}
	if !reflect.DeepEqual(got["limits"], expectedLimits) {
		t.Fatalf("limits do not match effective policy (including zero values): %#v", got["limits"])
	}
	if got["allow_registration"] != false || got["contact_email"] != v.ContactEmail || got["abuse_email"] != v.AbuseEmail || got["analytics_id"] != v.AnalyticsID || got["donate_url"] != v.DonateURL {
		t.Fatalf("public website fields were lost: %#v", got)
	}
	ads, ok := got["ads"].(map[string]any)
	if !ok || ads["client"] != v.AdsenseClient || !reflect.DeepEqual(ads["slots"], map[string]any{"home_mid": "12345"}) {
		t.Fatalf("valid public ad configuration was lost: %#v", got["ads"])
	}
	for _, secret := range []string{"private-", "smtp", "security_alerts", "require_email_verification", "indexnow", "verification"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("private settings appeared in public response: %q", secret)
		}
	}
	t.Setenv("ALLOW_REGISTRATION", "TrUe")
	_, overridden := privacyResponse(t, router, "/api/public/site", "198.51.100.21:32100", nil)
	if overridden["allow_registration"] != true {
		t.Fatal("public registration policy ignored the active environment override")
	}
}

func TestPublicPolicyDefaultsAndDisabledAds(t *testing.T) {
	previous := siteStore
	siteStore = nil
	t.Cleanup(func() { siteStore = previous })
	t.Setenv("ALLOW_REGISTRATION", "false")
	router := gin.New()
	(&server{}).registerPublicSiteRoutes(router)
	_, got := privacyResponse(t, router, "/api/public/site", "198.51.100.21:32100", nil)
	want := map[string]any{"tunnels_per_account": float64(10), "reserved_names_per_account": float64(3), "reserved_name_idle_days": float64(90)}
	if !reflect.DeepEqual(got["limits"], want) {
		t.Fatalf("public defaults differ from enforced settings: %#v", got["limits"])
	}
	if _, hasAds := got["ads"]; hasAds {
		t.Fatalf("disabled ad config appeared in public response: %#v", got["ads"])
	}
}

func TestPublicRoutesDoNotAllowUnauthenticatedAdminData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	s := &server{}
	s.registerPublicSiteRoutes(router)
	admin := router.Group("/api/admin")
	admin.Use(middleware.AuthMiddleware(auth.NewAuthService("privacy-test-signing-key", time.Hour)), middleware.AdminMiddleware())
	s.registerAdminRoutes(admin)
	(&accountMail{}).registerAdmin(admin)
	for _, path := range []string{"overview", "tunnels", "history", "ports", "subdomains", "blocks", "site-settings", "site-readiness", "mail", "ws"} {
		for _, token := range []string{"", "Bearer invalid-token"} {
			w, body := privacyResponse(t, router, "/api/admin/"+path, "198.51.100.21:32100", map[string]string{"Authorization": token})
			if w.Code != http.StatusUnauthorized || body["success"] != false || len(body) != 2 || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unauthenticated admin %s exposed data: %d %#v", path, w.Code, body)
			}
		}
	}
}
