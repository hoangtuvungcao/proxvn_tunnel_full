package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/middleware"
	"proxvn/backend/internal/models"
)

func connectionTestDefaults() connectionSettings {
	return connectionSettings{TunnelHost: "edge.example.test", TunnelPort: 8883, PublicHost: "203.0.113.9"}
}

func newConnectionTestDB(t *testing.T) *database.Database {
	t.Helper()
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "connection.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newConnectionTestServer(t *testing.T, db *database.Database, withCertificate bool) *server {
	t.Helper()
	t.Setenv("TUNNEL_HOST", "")
	s := &server{
		listenPort: 8882, publicHost: "203.0.113.9",
		cfg: &config.Config{Server: config.ServerConfig{SiteDomain: "example.test", DataDir: t.TempDir()}},
	}
	if withCertificate {
		if err := generateSelfSignedCert(filepath.Join(s.cfg.Server.DataDir, "server.crt"), filepath.Join(s.cfg.Server.DataDir, "server.key")); err != nil {
			t.Fatal(err)
		}
	}
	s.initConnectionSettings(db)
	return s
}

func connectionTestRouter(s *server, userID, role string) *gin.Engine {
	router := gin.New()
	s.registerPublicConnectionRoutes(router.Group("/api/public"))
	admin := router.Group("/api/admin")
	admin.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("role", role)
		c.Next()
	})
	s.registerAdminConnectionRoutes(admin)
	return router
}

func connectionTestRequest(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestConnectionSettingsValidateHostsPortsAndPins(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*connectionSettings)
	}{
		{"empty tunnel host", func(v *connectionSettings) { v.TunnelHost = "" }},
		{"empty public host", func(v *connectionSettings) { v.PublicHost = "" }},
		{"host scheme", func(v *connectionSettings) { v.TunnelHost = "https://edge.example.test" }},
		{"host port", func(v *connectionSettings) { v.TunnelHost = "edge.example.test:443" }},
		{"host path", func(v *connectionSettings) { v.PublicHost = "example.test/secret" }},
		{"host credentials", func(v *connectionSettings) { v.TunnelHost = "user@example.test" }},
		{"host query", func(v *connectionSettings) { v.TunnelHost = "example.test?x=1" }},
		{"host injection", func(v *connectionSettings) { v.TunnelHost = `example.test"><script>` }},
		{"host empty label", func(v *connectionSettings) { v.TunnelHost = "edge..example.test" }},
		{"host leading hyphen", func(v *connectionSettings) { v.TunnelHost = "-edge.example.test" }},
		{"host trailing hyphen", func(v *connectionSettings) { v.TunnelHost = "edge-.example.test" }},
		{"host underscore", func(v *connectionSettings) { v.TunnelHost = "edge_node.example.test" }},
		{"host wildcard", func(v *connectionSettings) { v.TunnelHost = "*.example.test" }},
		{"host label too long", func(v *connectionSettings) { v.TunnelHost = strings.Repeat("a", 64) + ".test" }},
		{"host too long", func(v *connectionSettings) { v.TunnelHost = strings.Repeat("valid.", 45) + strings.Repeat("a", 40) }},
		{"IPv6 zone", func(v *connectionSettings) { v.TunnelHost = "fe80::1%eth0" }},
		{"port zero", func(v *connectionSettings) { v.TunnelPort = 0 }},
		{"negative port", func(v *connectionSettings) { v.TunnelPort = -1 }},
		{"port overflow", func(v *connectionSettings) { v.TunnelPort = 65536 }},
		{"short pin", func(v *connectionSettings) { v.CurrentCertPin = "abcd" }},
		{"nonhex pin", func(v *connectionSettings) { v.CurrentCertPin = strings.Repeat("g", 64) }},
		{"uppercase pin", func(v *connectionSettings) { v.CurrentCertPin = strings.Repeat("A", 64) }},
		{"next pin malformed", func(v *connectionSettings) { v.NextCertPin = "sha256:abcd" }},
		{"duplicate pins", func(v *connectionSettings) {
			v.CurrentCertPin = strings.Repeat("a", 64)
			v.NextCertPin = strings.Repeat("a", 64)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := connectionTestDefaults()
			tc.edit(&value)
			if err := validateConnectionSettings(&value); err == nil {
				t.Fatalf("invalid setting accepted: %+v", value)
			}
		})
	}
	value := connectionSettings{
		TunnelHost: " EDGE.Example.Test. ", TunnelPort: 65535, PublicHost: "2001:0DB8::1",
		CurrentCertPin: " " + strings.Repeat("a", 64) + " ", NextCertPin: strings.Repeat("b", 64),
	}
	if err := validateConnectionSettings(&value); err != nil {
		t.Fatal(err)
	}
	if value.TunnelHost != "edge.example.test" || value.PublicHost != "2001:db8::1" || value.CurrentCertPin != strings.Repeat("a", 64) || value.NextCertPin != strings.Repeat("b", 64) {
		t.Fatalf("settings were not normalized: %+v", value)
	}
}

func TestConnectionSettingsDefaultsCaptureEnvironmentAndRemainDynamic(t *testing.T) {
	s := newConnectionTestServer(t, nil, false)
	if got := s.connectionConfig(); got.TunnelHost != "tunnel.example.test" || got.TunnelPort != 8883 || got.PublicHost != "203.0.113.9" {
		t.Fatalf("incorrect runtime defaults: %+v", got)
	}
	t.Setenv("TUNNEL_HOST", "edge.override.test")
	other := &server{listenPort: 9442, publicHost: "203.0.113.10", cfg: s.cfg}
	other.initConnectionSettings(nil)
	if other.tunnelHost() != "edge.override.test" || other.configuredTunnelAddress() != "edge.override.test:9443" {
		t.Fatalf("environment fallback was lost: %+v", other.connectionConfig())
	}
	patch, err := decodeConnectionSettingsPatch([]byte(`{"tunnel_host":"2001:db8::2","tunnel_port":443,"public_host":"public.example.test"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.connectionSettings.update(patch); err != nil {
		t.Fatal(err)
	}
	if s.tunnelHost() != "2001:db8::2" || s.configuredTunnelAddress() != "[2001:db8::2]:443" || s.advertisedPublicHost() != "public.example.test" {
		t.Fatalf("runtime consumers did not use updated values: %+v", s.connectionConfig())
	}
}

func TestConnectionSettingsAdminPartialUpdatePersistsAndInvalidatesSite(t *testing.T) {
	db := newConnectionTestDB(t)
	s := newConnectionTestServer(t, db, true)
	router := connectionTestRouter(s, "admin-id", "admin")
	pin := strings.Repeat("a", 64)
	w := connectionTestRequest(router, http.MethodPut, "/api/admin/connection-settings", `{"tunnel_host":"next.example.test","tunnel_port":9443,"current_cert_pin":"`+pin+`"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("initial update: %d %s", w.Code, w.Body.String())
	}
	generation := siteGeneration.Load()
	w = connectionTestRequest(router, http.MethodPut, "/api/admin/connection-settings", `{"public_host":"2001:db8::9","next_cert_pin":"`+strings.Repeat("b", 64)+`"}`)
	if w.Code != http.StatusOK || siteGeneration.Load() <= generation {
		t.Fatalf("partial update or invalidation failed: %d %s", w.Code, w.Body.String())
	}
	got := s.connectionConfig()
	if got.TunnelHost != "next.example.test" || got.TunnelPort != 9443 || got.CurrentCertPin != pin || got.PublicHost != "2001:db8::9" || got.NextCertPin != strings.Repeat("b", 64) {
		t.Fatalf("partial update discarded fields: %+v", got)
	}
	reloaded, healthy := newConnectionSettingsStore(db, connectionTestDefaults()).snapshot()
	if !healthy || reloaded != got {
		t.Fatalf("settings were not persisted: healthy=%v got=%+v", healthy, reloaded)
	}
	w = connectionTestRequest(router, http.MethodGet, "/api/admin/connection-settings", "")
	var response struct {
		Data struct {
			InstalledPin   string `json:"installed_cert_pin"`
			CurrentPin     string `json:"current_cert_pin"`
			DiscoveryURL   string `json:"discovery_url"`
			DiscoveryReady bool   `json:"discovery_ready"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || response.Data.InstalledPin != s.controlCertPin() || response.Data.CurrentPin != pin || response.Data.DiscoveryURL != "https://example.test/api/public/connection" || !response.Data.DiscoveryReady || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("admin view missing installed/migration state: %d %s", w.Code, w.Body.String())
	}
}

func TestConnectionSettingsStrictJSONRejectsWithoutMutation(t *testing.T) {
	s := newConnectionTestServer(t, nil, true)
	router := connectionTestRouter(s, "admin-id", "admin")
	before := s.connectionConfig()
	for _, body := range []string{
		``, `null`, `[]`, `"value"`, `{`, `{} {}`, `{"tunnel_host":"edge.example.test","unexpected":"x"}`,
		`{"tunnel_host":null}`, `{"tunnel_port":null}`, `{"tunnel_port":"443"}`, `{"tunnel_port":443.5}`,
		`{"current_cert_pin":123}`, `{"next_cert_pin":null}`, `{"public_host":false}`,
		`{"tunnel_host":"edge.example.test","tunnel_host":"other.example.test"}`, `{"TunnelHost":"other.example.test"}`,
		`{"tunnel_port":70000}`, `{"public_host":"https://bad.example.test"}`, `{"current_cert_pin":"bad-pin"}`,
	} {
		t.Run(body, func(t *testing.T) {
			generation := siteGeneration.Load()
			w := connectionTestRequest(router, http.MethodPut, "/api/admin/connection-settings", body)
			if w.Code != http.StatusBadRequest || s.connectionConfig() != before || siteGeneration.Load() != generation {
				t.Fatalf("invalid update changed settings: status=%d body=%s config=%+v", w.Code, w.Body.String(), s.connectionConfig())
			}
		})
	}
	w := connectionTestRequest(router, http.MethodPut, "/api/admin/connection-settings", `{"tunnel_host":"`+strings.Repeat("x", 16<<10)+`"}`)
	if w.Code != http.StatusRequestEntityTooLarge || s.connectionConfig() != before {
		t.Fatalf("oversized request accepted: %d", w.Code)
	}
}

func TestConnectionSettingsPublicDiscoveryOnlyExposesTrustedEndpoint(t *testing.T) {
	s := newConnectionTestServer(t, nil, true)
	router := connectionTestRouter(s, "admin-id", "admin")
	w := connectionTestRequest(router, http.MethodGet, "/api/public/connection", "")
	var response struct {
		Success bool `json:"success"`
		Data    struct {
			Version int      `json:"version"`
			Address string   `json:"tunnel_addr"`
			Pins    []string `json:"cert_pins"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || !response.Success || response.Data.Version != 1 || response.Data.Address != "tunnel.example.test:8883" || len(response.Data.Pins) != 1 || response.Data.Pins[0] != s.controlCertPin() || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected default discovery: %d %s", w.Code, w.Body.String())
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(fields["data"], &data); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 2 || len(data) != 3 {
		t.Fatalf("public discovery exposed additional fields: %s", w.Body.String())
	}
	for _, secret := range []string{"public_host", "installed_cert_pin", "data_dir", "server.key", s.cfg.Server.DataDir} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("public discovery leaked %q: %s", secret, w.Body.String())
		}
	}
	current, next := strings.Repeat("c", 64), strings.Repeat("d", 64)
	w = connectionTestRequest(router, http.MethodPut, "/api/admin/connection-settings", `{"tunnel_host":"2001:db8::10","tunnel_port":443,"current_cert_pin":"`+current+`","next_cert_pin":"`+next+`"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("migration staging failed: %d %s", w.Code, w.Body.String())
	}
	w = connectionTestRequest(router, http.MethodGet, "/api/public/connection", "")
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || response.Data.Address != "[2001:db8::10]:443" || len(response.Data.Pins) != 2 || response.Data.Pins[0] != current || response.Data.Pins[1] != next {
		t.Fatalf("staged migration discovery: %d %s", w.Code, w.Body.String())
	}
}

func TestConnectionSettingsPublicDiscoveryFailsClosedAndAdminCanRepair(t *testing.T) {
	for _, saved := range []any{
		map[string]any{"tunnel_host": "https://unsafe.example.test"},
		map[string]any{"tunnel_port": -1},
		map[string]any{"current_cert_pin": "not-a-pin"},
		map[string]any{"private_key": "never-publish-this"},
		map[string]any{"tunnel_host": nil},
		"not-an-object",
		nil,
	} {
		t.Run(fmt.Sprint(saved), func(t *testing.T) {
			db := newConnectionTestDB(t)
			if err := db.SetSetting("connection", saved); err != nil {
				t.Fatal(err)
			}
			s := newConnectionTestServer(t, db, true)
			router := connectionTestRouter(s, "admin-id", "admin")
			w := connectionTestRequest(router, http.MethodGet, "/api/public/connection", "")
			if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "never-publish-this") {
				t.Fatalf("invalid saved state published: %d %s", w.Code, w.Body.String())
			}
			w = connectionTestRequest(router, http.MethodGet, "/api/admin/connection-settings", "")
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"discovery_ready":false`) {
				t.Fatalf("admin did not see disabled discovery: %d %s", w.Code, w.Body.String())
			}
			w = connectionTestRequest(router, http.MethodPut, "/api/admin/connection-settings", `{"tunnel_host":"repaired.example.test"}`)
			if w.Code != http.StatusOK {
				t.Fatalf("admin could not repair invalid settings: %d %s", w.Code, w.Body.String())
			}
			w = connectionTestRequest(router, http.MethodGet, "/api/public/connection", "")
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "repaired.example.test:8883") {
				t.Fatalf("valid saved repair was not published: %d %s", w.Code, w.Body.String())
			}
		})
	}
	s := newConnectionTestServer(t, nil, false)
	router := connectionTestRouter(s, "admin-id", "admin")
	w := connectionTestRequest(router, http.MethodGet, "/api/public/connection", "")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing installed certificate accepted: %d %s", w.Code, w.Body.String())
	}
	// A staged next pin cannot become the current trust anchor by itself.
	w = connectionTestRequest(router, http.MethodPut, "/api/admin/connection-settings", `{"next_cert_pin":"`+strings.Repeat("e", 64)+`"}`)
	if w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	if w = connectionTestRequest(router, http.MethodGet, "/api/public/connection", ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("next pin alone enabled discovery: %d %s", w.Code, w.Body.String())
	}
}

func TestConnectionSettingsAdminHandlersCheckIdentityAndRole(t *testing.T) {
	s := newConnectionTestServer(t, nil, false)
	before := s.connectionConfig()
	for _, tc := range []struct {
		uid, role string
		status    int
	}{
		{"", "", http.StatusUnauthorized},
		{"", "admin", http.StatusUnauthorized},
		{"user-id", "user", http.StatusForbidden},
		{"user-id", "superuser", http.StatusForbidden},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPut} {
			w := connectionTestRequest(connectionTestRouter(s, tc.uid, tc.role), method, "/api/admin/connection-settings", `{"tunnel_host":"forbidden.example.test"}`)
			if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || s.connectionConfig() != before {
				t.Fatalf("unauthorized %s uid=%q role=%q: %d %s", method, tc.uid, tc.role, w.Code, w.Body.String())
			}
		}
	}
}

func TestConnectionSettingsAdminUsesLiveDatabaseRole(t *testing.T) {
	db := newConnectionTestDB(t)
	s := newConnectionTestServer(t, db, false)
	service := auth.NewAuthService("connection-settings-test-signing-key", time.Hour)
	var admin, user *models.User
	for _, entry := range []struct{ name, role string }{{"connection-admin", "admin"}, {"connection-spare-admin", "admin"}, {"connection-user", "user"}} {
		u := &models.User{Username: entry.name, Email: entry.name + "@example.test", Password: "hashed-password", Role: entry.role}
		if err := db.CreateUser(u); err != nil {
			t.Fatal(err)
		}
		if entry.name == "connection-admin" {
			admin = u
		} else if entry.role == "user" {
			user = u
		}
	}
	adminToken, err := service.GenerateToken(admin)
	if err != nil {
		t.Fatal(err)
	}
	userToken, err := service.GenerateToken(user)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	group := router.Group("/api/admin", middleware.AuthMiddleware(service, db), middleware.AdminMiddleware())
	s.registerAdminConnectionRoutes(group)
	request := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/admin/connection-settings", strings.NewReader(`{"tunnel_port":9443}`))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	for _, tc := range []struct {
		token  string
		status int
	}{{"", http.StatusUnauthorized}, {userToken, http.StatusForbidden}, {adminToken, http.StatusOK}} {
		if w := request(tc.token); w.Code != tc.status {
			t.Fatalf("authenticated connection settings request: %d %s; want %d", w.Code, w.Body.String(), tc.status)
		}
	}
	if err := db.SetUserRole(admin.ID.String(), "user"); err != nil {
		t.Fatal(err)
	}
	if w := request(adminToken); w.Code != http.StatusForbidden {
		t.Fatalf("stale admin token retained access after demotion: %d %s", w.Code, w.Body.String())
	}
}

func TestConnectionSettingsPersistenceFailureNeverPublishes(t *testing.T) {
	db := newConnectionTestDB(t)
	s := newConnectionTestServer(t, db, false)
	before := s.connectionConfig()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	generation := siteGeneration.Load()
	w := connectionTestRequest(connectionTestRouter(s, "admin-id", "admin"), http.MethodPut, "/api/admin/connection-settings", `{"tunnel_host":"not-persisted.example.test"}`)
	if w.Code != http.StatusInternalServerError || s.connectionConfig() != before || siteGeneration.Load() != generation {
		t.Fatalf("failed database write was published: %d %s %+v", w.Code, w.Body.String(), s.connectionConfig())
	}
	if strings.Contains(w.Body.String(), "sql:") || strings.Contains(w.Body.String(), "database is closed") {
		t.Fatalf("internal database error leaked: %s", w.Body.String())
	}
}

func TestConnectionSettingsConcurrentUpdatesAndSnapshotsRemainConsistent(t *testing.T) {
	store := newConnectionSettingsStore(nil, connectionTestDefaults())
	start := make(chan struct{})
	errCh := make(chan error, 16)
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			<-start
			for iteration := range 100 {
				host := fmt.Sprintf("node-%d-%d.example.test", worker, iteration)
				port := 10000 + worker*100 + iteration
				patch, err := decodeConnectionSettingsPatch([]byte(fmt.Sprintf(`{"tunnel_host":%q,"tunnel_port":%d}`, host, port)))
				if err == nil {
					_, err = store.update(patch)
				}
				if err != nil {
					errCh <- err
					return
				}
				value, healthy := store.snapshot()
				var gotWorker, gotIteration int
				if _, err := fmt.Sscanf(value.TunnelHost, "node-%d-%d.example.test", &gotWorker, &gotIteration); err != nil || !healthy || value.TunnelPort != 10000+gotWorker*100+gotIteration {
					errCh <- fmt.Errorf("incoherent snapshot: %+v healthy=%v", value, healthy)
					return
				}
			}
		}(worker)
	}
	close(start)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
	// Independent edits must survive a concurrent read/merge/write cycle.
	store = newConnectionSettingsStore(nil, connectionTestDefaults())
	patchHost, _ := decodeConnectionSettingsPatch([]byte(`{"tunnel_host":"merged.example.test"}`))
	patchPort, _ := decodeConnectionSettingsPatch([]byte(`{"tunnel_port":443}`))
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = store.update(patchHost) }()
	go func() { defer wg.Done(); _, _ = store.update(patchPort) }()
	wg.Wait()
	if value, _ := store.snapshot(); value.TunnelHost != "merged.example.test" || value.TunnelPort != 443 {
		t.Fatalf("concurrent partial update lost fields: %+v", value)
	}
}
