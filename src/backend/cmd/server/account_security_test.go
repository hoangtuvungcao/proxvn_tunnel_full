package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/middleware"
	"proxvn/backend/internal/models"
)

func accountSecurityFixture(t *testing.T) (*server, *gin.Engine, *models.User, *models.User, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "account-security.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	previous := siteStore
	siteStore = &siteSettingsStore{cur: defaultSiteSettings()}
	t.Cleanup(func() { siteStore = previous })
	users := []*models.User{
		{Username: "alice", Email: "alice@example.test", Password: "alice-password-hash", Role: models.UserRoleUser, APIKey: database.NewAPIKey()},
		{Username: "bob", Email: "bob@example.test", Password: "bob-password-hash", Role: models.UserRoleUser, APIKey: database.NewAPIKey()},
	}
	for _, user := range users {
		if err := db.CreateUser(user); err != nil {
			t.Fatal(err)
		}
	}
	service := auth.NewAuthService("account-security-signing-key", time.Hour)
	token, err := service.GenerateToken(users[0])
	if err != nil {
		t.Fatal(err)
	}
	s := sessionTestServer()
	s.db = db
	s.httpProxy = httpproxy.NewHTTPProxyServer(nil, "tunnel.example.test", "example.test", 443, nil, nil)
	router := gin.New()
	s.registerAccountRoutes(router.Group("/api", middleware.AuthMiddleware(service, db)))
	return s, router, users[0], users[1], token
}

func accountSecurityRequest(router http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestAccountTunnelsAreIsolatedAndOnlyOwnerCanStop(t *testing.T) {
	s, router, alice, bob, token := accountSecurityFixture(t)
	for _, tc := range []struct{ id, owner string }{
		{"alice-tunnel", database.NormID(alice.ID.String())},
		{"bob-private-tunnel", database.NormID(bob.ID.String())},
		{"anonymous-tunnel", ""},
	} {
		sess := testClientSession(s, tc.id, tc.id+"-secret")
		sess.userID = tc.owner
		s.clients[sess.clientID] = sess
	}
	w := accountSecurityRequest(router, token, http.MethodGet, "/api/me/tunnels", "")
	var response struct {
		Data []liveTunnel `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != http.StatusOK || len(response.Data) != 1 || response.Data[0].ID != "alice-tunnel" {
		t.Fatalf("account tunnel isolation failed: %d %s err=%v", w.Code, w.Body, err)
	}
	for _, id := range []string{"bob-private-tunnel", "anonymous-tunnel", "unknown"} {
		w = accountSecurityRequest(router, token, http.MethodPost, "/api/me/tunnels/"+id+"/stop", "{}")
		if w.Code != http.StatusNotFound {
			t.Fatalf("cross-account stop %q: %d %s", id, w.Code, w.Body)
		}
	}
	w = accountSecurityRequest(router, token, http.MethodPost, "/api/me/tunnels/alice-tunnel/stop", "{}")
	if w.Code != http.StatusOK {
		t.Fatalf("owner stop: %d %s", w.Code, w.Body)
	}
	for id, sess := range s.clients {
		select {
		case <-sess.done:
			if id != "alice-tunnel" {
				t.Fatalf("stopping own tunnel disconnected %q", id)
			}
		default:
			if id == "alice-tunnel" {
				t.Fatal("owner's session remained open")
			}
		}
	}
}

func TestAccountClaimsRespectLiveAndReconnectOwnership(t *testing.T) {
	for _, tc := range []struct {
		name       string
		liveOwner  string
		reserved   bool
		expired    bool
		storeFails bool
		want       int
	}{
		{name: "available", want: http.StatusOK},
		{name: "offline reservation", reserved: true, want: http.StatusConflict},
		{name: "expired reservation", reserved: true, expired: true, want: http.StatusOK},
		{name: "other live tunnel", liveOwner: "bob", want: http.StatusConflict},
		{name: "own live tunnel", liveOwner: "alice", reserved: true, want: http.StatusOK},
		{name: "unknown reservation ownership", storeFails: true, want: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, router, alice, bob, token := accountSecurityFixture(t)
			const sub = "protected-name"
			if tc.reserved {
				ttl := time.Hour
				if tc.expired {
					ttl = -time.Hour
				}
				if err := s.reservations.ReserveSubdomain("reconnect-secret", sub, ttl); err != nil {
					t.Fatal(err)
				}
			}
			if tc.liveOwner != "" {
				sess := testClientSession(s, "live-client", "reconnect-secret")
				sess.protocol, sess.subdomain = "http", sub
				owner := alice
				if tc.liveOwner == "bob" {
					owner = bob
				}
				sess.userID = database.NormID(owner.ID.String())
				s.clients[sess.clientID] = sess
				if err := s.httpProxy.RegisterClient(sub, sess); err != nil {
					t.Fatal(err)
				}
			}
			if tc.storeFails {
				s.reservations = failingOwnershipStore{s.reservations}
			}
			w := accountSecurityRequest(router, token, http.MethodPost, "/api/me/subdomains", `{"subdomain":"`+sub+`"}`)
			if w.Code != tc.want {
				t.Fatalf("claim status: %d %s; want %d", w.Code, w.Body, tc.want)
			}
			owner, err := s.db.GetSubdomainOwner(sub)
			if err != nil {
				t.Fatal(err)
			}
			if (tc.want == http.StatusOK && owner != database.NormID(alice.ID.String())) || (tc.want != http.StatusOK && owner != "") {
				t.Fatalf("claim changed ownership unexpectedly: owner=%q status=%d", owner, w.Code)
			}
		})
	}
}

func TestAccountCannotReleaseOtherClaimOrRotateOtherCredential(t *testing.T) {
	s, router, alice, bob, token := accountSecurityFixture(t)
	if err := s.db.ClaimSubdomain(bob.ID.String(), "bob-name"); err != nil {
		t.Fatal(err)
	}
	w := accountSecurityRequest(router, token, http.MethodDelete, "/api/me/subdomains/bob-name", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("released another account's claim: %d %s", w.Code, w.Body)
	}
	owner, err := s.db.GetSubdomainOwner("bob-name")
	if err != nil || owner != database.NormID(bob.ID.String()) {
		t.Fatalf("claim ownership changed: %q %v", owner, err)
	}
	w = accountSecurityRequest(router, token, http.MethodPost, "/api/me/api-key", `{"user_id":"`+bob.ID.String()+`"}`)
	var response struct {
		Data struct {
			APIKey string `json:"api_key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != http.StatusOK || response.Data.APIKey == "" {
		t.Fatalf("self-service key rotation: %d %s err=%v", w.Code, w.Body, err)
	}
	currentAlice, err := s.db.GetUserByID(alice.ID.String())
	if err != nil || currentAlice.APIKey != response.Data.APIKey || currentAlice.APIKey == alice.APIKey {
		t.Fatalf("own credential was not rotated: %v", err)
	}
	currentBob, err := s.db.GetUserByID(bob.ID.String())
	if err != nil || currentBob.APIKey != bob.APIKey || strings.Contains(w.Body.String(), bob.APIKey) {
		t.Fatalf("rotation changed or disclosed another account's credential: %v", err)
	}
	if _, err := s.db.GetUserByAPIKey(alice.APIKey); err == nil {
		t.Fatal("previous API key still authenticates after rotation")
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/me/tunnels"},
		{http.MethodGet, "/api/me/subdomains"},
		{http.MethodPost, "/api/me/api-key"},
		{http.MethodDelete, "/api/me/subdomains/bob-name"},
	} {
		if w := accountSecurityRequest(router, "", route.method, route.path, "{}"); w.Code != http.StatusUnauthorized || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unauthenticated account route %s %s: %d %s", route.method, route.path, w.Code, w.Body)
		}
	}
}
