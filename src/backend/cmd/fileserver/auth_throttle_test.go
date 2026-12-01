package fileserver

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func authThrottleRequest(manager *SessionManager, kind, peer, password string, headers http.Header) *httptest.ResponseRecorder {
	var request *http.Request
	var handler http.Handler
	if kind == "login" {
		body, _ := json.Marshal(map[string]string{"username": "owner", "password": password})
		request = httptest.NewRequest(http.MethodPost, "http://share.example/api/login", strings.NewReader(string(body)))
		request.Header.Set("Content-Type", "application/json")
		handler = HandleLogin(manager)
	} else {
		request = httptest.NewRequest(http.MethodGet, "http://share.example/webdav/file.txt", nil)
		request.SetBasicAuth("owner", password)
		handler = PasswordAuthMiddleware(manager)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
	}
	request.RemoteAddr = net.JoinHostPort(peer, "12345")
	for name, values := range headers {
		request.Header[name] = append([]string(nil), values...)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func requireAuthStatus(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("status=%d want=%d body=%s", response.Code, status, response.Body.String())
	}
	if status == http.StatusTooManyRequests {
		retry, err := strconv.Atoi(response.Header().Get("Retry-After"))
		if err != nil || retry < 1 || retry > int(authRetryDelay/time.Second) {
			t.Fatalf("invalid Retry-After header %q", response.Header().Get("Retry-After"))
		}
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("throttle response may be cached")
		}
	}
}

func TestAuthThrottleSharedByLoginAndBasic(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	const peer = "203.0.113.20"
	for i := 0; i < maxAuthFailures; i++ {
		kind, want := "login", http.StatusUnauthorized
		if i%2 == 1 {
			kind = "basic"
		}
		if i == maxAuthFailures-1 {
			want = http.StatusTooManyRequests
		}
		requireAuthStatus(t, authThrottleRequest(manager, kind, peer, "wrong", nil), want)
	}
	for _, kind := range []string{"login", "basic"} {
		requireAuthStatus(t, authThrottleRequest(manager, kind, peer, "secret", nil), http.StatusTooManyRequests)
	}
	// A block follows the numeric peer, not every visitor of this share.
	requireAuthStatus(t, authThrottleRequest(manager, "login", "203.0.113.21", "secret", nil), http.StatusOK)
}

func TestAuthThrottleFreshPasswordSuccessResetsFailures(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	const peer = "203.0.113.22"
	for i := 0; i < maxAuthFailures-1; i++ {
		requireAuthStatus(t, authThrottleRequest(manager, "basic", peer, "wrong", nil), http.StatusUnauthorized)
	}
	requireAuthStatus(t, authThrottleRequest(manager, "login", peer, "secret", nil), http.StatusOK)
	for i := 0; i < maxAuthFailures-1; i++ {
		requireAuthStatus(t, authThrottleRequest(manager, "login", peer, "wrong", nil), http.StatusUnauthorized)
	}
	requireAuthStatus(t, authThrottleRequest(manager, "basic", peer, "wrong", nil), http.StatusTooManyRequests)
}

func TestAuthThrottleSessionsDoNotResetFailuresOrGetLockedOut(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	token, err := manager.CreateSession()
	if err != nil {
		t.Fatal(err)
	}
	const peer = "203.0.113.23"
	for i := 0; i < maxAuthFailures-1; i++ {
		requireAuthStatus(t, authThrottleRequest(manager, "login", peer, "wrong", nil), http.StatusUnauthorized)
	}
	for _, headers := range []http.Header{
		{"Cookie": {"proxvn_session=" + token}},
		{"Authorization": {"Bearer " + token}},
	} {
		requireAuthStatus(t, authThrottleRequest(manager, "basic", peer, "wrong", headers), http.StatusOK)
	}
	requireAuthStatus(t, authThrottleRequest(manager, "basic", peer, "wrong", nil), http.StatusTooManyRequests)
	for _, headers := range []http.Header{
		{"Cookie": {"proxvn_session=" + token}},
		{"Authorization": {"Bearer " + token}},
	} {
		requireAuthStatus(t, authThrottleRequest(manager, "basic", peer, "wrong", headers), http.StatusOK)
	}
}

func TestAuthThrottleIgnoresSpoofedRemoteForwardingHeaders(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	const attacker, other = "203.0.113.24", "203.0.113.25"
	for i := 0; i < maxAuthFailures; i++ {
		claimed := fmt.Sprintf("198.51.100.%d", i+1)
		headers := http.Header{
			"X-Real-Ip":        {claimed},
			"X-Forwarded-For":  {claimed},
			"Cf-Connecting-Ip": {claimed},
		}
		want := http.StatusUnauthorized
		if i == maxAuthFailures-1 {
			want = http.StatusTooManyRequests
		}
		requireAuthStatus(t, authThrottleRequest(manager, "login", attacker, "wrong", headers), want)
	}
	headers := http.Header{"X-Real-Ip": {attacker}, "X-Forwarded-For": {attacker}}
	requireAuthStatus(t, authThrottleRequest(manager, "basic", other, "secret", headers), http.StatusOK)
}

func TestAuthThrottleUsesSanitizedLoopbackVisitorIdentity(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	headers := http.Header{"X-Real-Ip": {"203.0.113.26"}, "X-Forwarded-For": {"203.0.113.26"}}
	for i := 0; i < maxAuthFailures; i++ {
		want := http.StatusUnauthorized
		if i == maxAuthFailures-1 {
			want = http.StatusTooManyRequests
		}
		requireAuthStatus(t, authThrottleRequest(manager, "basic", "127.0.0.1", "wrong", headers), want)
	}
	// IPv6 loopback and a different source port share the same visitor budget.
	requireAuthStatus(t, authThrottleRequest(manager, "login", "::1", "secret", headers), http.StatusTooManyRequests)
	other := http.Header{"X-Real-Ip": {"203.0.113.27"}, "X-Forwarded-For": {"203.0.113.27"}}
	requireAuthStatus(t, authThrottleRequest(manager, "login", "127.0.0.1", "secret", other), http.StatusOK)
}

func TestAuthPeerRejectsAmbiguousForwardingIdentity(t *testing.T) {
	for _, headers := range []http.Header{
		{"X-Real-Ip": {"203.0.113.30"}},
		{"X-Forwarded-For": {"203.0.113.30"}},
		{"X-Real-Ip": {"203.0.113.30"}, "X-Forwarded-For": {"203.0.113.31"}},
		{"X-Real-Ip": {"203.0.113.30", "203.0.113.31"}, "X-Forwarded-For": {"203.0.113.30"}},
		{"X-Real-Ip": {"203.0.113.30"}, "X-Forwarded-For": {"203.0.113.31, 203.0.113.30"}},
		{"X-Real-Ip": {"not-an-ip"}, "X-Forwarded-For": {"not-an-ip"}},
	} {
		request := httptest.NewRequest(http.MethodGet, "http://share.example/webdav/", nil)
		request.RemoteAddr = "127.0.0.1:12345"
		request.Header = headers
		if got := authPeerKey(request); got != "127.0.0.1" {
			t.Fatalf("ambiguous identity selected key %q for %v", got, headers)
		}
	}
}

func TestAuthThrottleExpiryAndBoundedStorage(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	const peer = "203.0.113.32"
	for i := 0; i < maxAuthFailures; i++ {
		authThrottleRequest(manager, "login", peer, "wrong", nil)
	}
	manager.authMu.Lock()
	manager.authFailures[peer].blockedUntil = time.Now().Add(-time.Second)
	manager.authMu.Unlock()
	requireAuthStatus(t, authThrottleRequest(manager, "basic", peer, "secret", nil), http.StatusOK)

	for i := 1; i <= maxAuthPeers; i++ {
		authThrottleRequest(manager, "basic", fmt.Sprintf("2001:db8::%x", i), "wrong", nil)
	}
	manager.authMu.Lock()
	manager.authFailures["2001:db8::1"].lastSeen = time.Now().Add(-time.Hour)
	manager.authMu.Unlock()
	authThrottleRequest(manager, "login", "203.0.113.33", "wrong", nil)
	manager.authMu.Lock()
	defer manager.authMu.Unlock()
	if len(manager.authFailures) != maxAuthPeers {
		t.Fatalf("failure map has %d entries, want %d", len(manager.authFailures), maxAuthPeers)
	}
	if _, exists := manager.authFailures["2001:db8::1"]; exists {
		t.Fatal("least recently used failure entry was not evicted")
	}
}

func TestAuthThrottleConcurrentFailuresRespectBudget(t *testing.T) {
	manager := NewSessionManager("owner", "secret")
	const clients = 24
	responses := make(chan int, clients)
	var writers sync.WaitGroup
	for i := 0; i < clients; i++ {
		writers.Add(1)
		go func(i int) {
			defer writers.Done()
			kind := "login"
			if i%2 == 0 {
				kind = "basic"
			}
			responses <- authThrottleRequest(manager, kind, "203.0.113.34", "wrong", nil).Code
		}(i)
	}
	writers.Wait()
	close(responses)
	unauthorized, throttled := 0, 0
	for status := range responses {
		switch status {
		case http.StatusUnauthorized:
			unauthorized++
		case http.StatusTooManyRequests:
			throttled++
		default:
			t.Errorf("unexpected status %d", status)
		}
	}
	if unauthorized != maxAuthFailures-1 || throttled != clients-maxAuthFailures+1 {
		t.Fatalf("unauthorized=%d throttled=%d", unauthorized, throttled)
	}
}
