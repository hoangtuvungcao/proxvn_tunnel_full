package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	httpproxy "proxvn/backend/internal/http"
)

func testLinkServer(mode string) *server {
	s := &server{}
	s.link = &linkState{byRef: map[string]*linkResource{}, byUser: map[string]*linkResource{}, ports: map[int]string{}, seen: map[string]int64{}}
	s.link.settings = linkSettings{Mode: mode, Key: "nwl1_current"}
	return s
}

func edgeSig(key, sub string, t int64) string {
	ts := strconv.FormatInt(t, 10)
	return ts + "." + hmacHex(EdgeKey(key), sub+"\n"+ts)
}

func TestLinkEdgeGate(t *testing.T) {
	s := testLinkServer(linkModeActive)
	now := time.Now().Unix()
	try := func(v, sub string) bool {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if v != "" {
			r.Header.Set(httpproxy.EdgeHeader, v)
		}
		return s.linkEdgeGate(r, sub)
	}
	if !try(edgeSig("nwl1_current", "o-abc", now), "o-abc") {
		t.Fatal("valid edge signature refused")
	}
	if try(edgeSig("nwl1_current", "o-abc", now), "o-other") {
		t.Fatal("signature for one origin accepted for another")
	}
	if try(edgeSig("nwl1_current", "o-abc", now-3*linkWindow), "o-abc") {
		t.Fatal("expired signature accepted")
	}
	if try(edgeSig("nwl1_wrong", "o-abc", now), "o-abc") {
		t.Fatal("signature from another key accepted")
	}
	// the management key itself must not work as an edge key
	ts := strconv.FormatInt(now, 10)
	if try(ts+"."+hmacHex("nwl1_current", "o-abc\n"+ts), "o-abc") {
		t.Fatal("link key accepted where the derived edge key is required")
	}
	if try("", "o-abc") || try("garbage", "o-abc") || try(ts+".zz", "o-abc") {
		t.Fatal("malformed header accepted")
	}
	// previous key: valid only until PrevUntil
	s.link.settings.PrevKey, s.link.settings.PrevUntil = "nwl1_old", now+60
	if !try(edgeSig("nwl1_old", "o-abc", now), "o-abc") {
		t.Fatal("previous key refused inside its overlap window")
	}
	s.link.settings.PrevUntil = now - 1
	if try(edgeSig("nwl1_old", "o-abc", now), "o-abc") {
		t.Fatal("previous key accepted after its overlap window")
	}
	// paused keeps traffic flowing; off stops it
	s.link.settings.Mode = linkModePaused
	if !try(edgeSig("nwl1_current", "o-abc", now), "o-abc") {
		t.Fatal("paused link must keep edge traffic flowing")
	}
	s.link.settings.Mode = linkModeOff
	if try(edgeSig("nwl1_current", "o-abc", now), "o-abc") {
		t.Fatal("edge traffic accepted with the link off")
	}
	if (&server{}).linkEdgeGate(httptest.NewRequest(http.MethodGet, "/", nil), "o-abc") {
		t.Fatal("edge gate open without a link")
	}
}

func signLink(key, method, uri, body string, t int64) http.Header {
	sum := sha256.Sum256([]byte(body))
	ts := strconv.FormatInt(t, 10)
	h := http.Header{}
	h.Set("X-Link-Version", "1")
	h.Set("X-Link-Time", ts)
	h.Set("X-Link-Sig", hmacHex(key, method+"\n"+uri+"\n"+ts+"\n"+hex.EncodeToString(sum[:])))
	return h
}

func TestLinkAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := testLinkServer(linkModeActive)
	router := gin.New()
	s.registerLinkRoutes(router)
	do := func(h http.Header, method, uri, body string) int {
		r := httptest.NewRequest(method, uri, strings.NewReader(body))
		for k, v := range h {
			r.Header[k] = v
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w.Code
	}
	now := time.Now().Unix()
	h := signLink("nwl1_current", "GET", "/api/link/v1/resources", "", now)
	if got := do(h, "GET", "/api/link/v1/resources", ""); got != http.StatusOK {
		t.Fatalf("signed call = %d; want 200", got)
	}
	if got := do(h, "GET", "/api/link/v1/resources", ""); got != http.StatusUnauthorized {
		t.Fatalf("replayed call = %d; want 401", got)
	}
	if got := do(signLink("nwl1_current", "GET", "/api/link/v1/shield", "", now), "GET", "/api/link/v1/resources", ""); got != http.StatusUnauthorized {
		t.Fatalf("signature for another path = %d; want 401", got)
	}
	if got := do(signLink("nwl1_current", "GET", "/api/link/v1/resources", "", now-10*linkWindow), "GET", "/api/link/v1/resources", ""); got != http.StatusUnauthorized {
		t.Fatalf("old timestamp = %d; want 401", got)
	}
	if got := do(signLink(EdgeKey("nwl1_current"), "GET", "/api/link/v1/resources", "", now), "GET", "/api/link/v1/resources", ""); got != http.StatusUnauthorized {
		t.Fatalf("edge key on the management API = %d; want 401", got)
	}
	// the body is covered by the signature
	h = signLink("nwl1_current", "PUT", "/api/link/v1/l4/app1", `{"protocol":"tcp"}`, now)
	if got := do(h, "PUT", "/api/link/v1/l4/app1", `{"protocol":"udp"}`); got != http.StatusUnauthorized {
		t.Fatalf("tampered body = %d; want 401", got)
	}
	v0 := signLink("nwl1_current", "GET", "/api/link/v1/resources", "", now+1)
	v0.Set("X-Link-Version", "0")
	if got := do(v0, "GET", "/api/link/v1/resources", ""); got != http.StatusBadRequest {
		t.Fatalf("unknown version = %d; want 400", got)
	}
	s.link.settings.Mode = linkModeOff
	if got := do(signLink("nwl1_current", "GET", "/api/link/v1/resources", "", now+2), "GET", "/api/link/v1/resources", ""); got != http.StatusNotFound {
		t.Fatalf("link off = %d; want 404", got)
	}
}

func TestLinkPolicy(t *testing.T) {
	s := testLinkServer(linkModeActive)
	s.link.index(&linkResource{Ref: "site1", Kind: "origin", UserID: "u-origin", Subdomain: "o-abcdefghij", State: "active"})
	s.link.index(&linkResource{Ref: "app1", Kind: "l4", UserID: "u-app", Protocol: "tcp", Port: 15001, State: "active"})
	s.link.index(&linkResource{Ref: "gone", Kind: "l4", UserID: "u-gone", Protocol: "tcp", Port: 15002, State: "suspended"})

	sess := &clientSession{userID: "u-origin", protocol: "http"}
	sub, port := "chosen", 0
	if err := s.linkPolicy(sess, &sub, &port); err != nil || sub != "o-abcdefghij" || !sess.EdgeOnly() {
		t.Fatalf("origin policy: err=%v sub=%q edge=%v", err, sub, sess.EdgeOnly())
	}
	if err := s.linkPolicy(&clientSession{userID: "u-origin", protocol: "tcp"}, &sub, &port); err == nil {
		t.Fatal("origin key accepted for a TCP tunnel")
	}
	if err := s.linkPolicy(&clientSession{userID: "u-origin", protocol: "http", passthrough: true}, &sub, &port); err == nil {
		t.Fatal("origin key accepted for TLS passthrough (would bypass the WAF)")
	}
	app := &clientSession{userID: "u-app", protocol: "tcp"}
	port = 12345
	if err := s.linkPolicy(app, &sub, &port); err != nil || port != 15001 || app.linkPort != 15001 || app.EdgeOnly() {
		t.Fatalf("l4 policy: err=%v port=%d", err, port)
	}
	if err := s.linkPolicy(&clientSession{userID: "u-app", protocol: "udp"}, &sub, &port); err == nil {
		t.Fatal("tcp app key accepted for udp")
	}
	if err := s.linkPolicy(&clientSession{userID: "u-gone", protocol: "tcp"}, &sub, &port); err == nil {
		t.Fatal("suspended resource accepted")
	}
	plain := &clientSession{userID: "u-other", protocol: "http"}
	sub = "mine"
	if err := s.linkPolicy(plain, &sub, &port); err != nil || sub != "mine" || plain.EdgeOnly() {
		t.Fatal("ordinary account changed by the link policy")
	}
	if owner, ok := s.linkPortOwner(15001); !ok || owner != "u-app" {
		t.Fatal("fixed port owner not indexed")
	}
}

// Fixed vector shared with NovaWAF's edge/tunnel_test.go.
func TestEdgeSignatureVector(t *testing.T) {
	if k := EdgeKey("nwl1_test"); k != "f3f6f4d0be9c8c29f042f27d0ce2e5312742dcffc583477338c66f131b619be4" {
		t.Fatalf("edge key %s", k)
	}
	if got := edgeSig("nwl1_test", "o-abc", 1700000000); got != "1700000000.92b6ae7156ba52ff6d3657c1cd78a29a16064250095828be3f0ad4855ebd60ee" {
		t.Fatalf("signature %s", got)
	}
}
