package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"proxvn/backend/internal/tunnel"
)

func legacyTestClient(addr string) *client {
	return &client{localAddr: addr, protocol: "http", state: tunnel.NewStateMachine(), ctrlQueue: tunnel.NewControlMessageQueue()}
}

func TestLegacyProxyReturnsRedirectToVisitor(t *testing.T) {
	var contacted atomic.Int32
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { contacted.Add(1) }))
	defer external.Close()
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, external.URL, http.StatusFound) }))
	defer local.Close()
	c := legacyTestClient(strings.TrimPrefix(local.URL, "http://"))
	c.handleHTTPRequest(tunnel.Message{ID: "request", Method: http.MethodGet, Path: "/redirect"})
	responses := c.ctrlQueue.PopAll()
	if len(responses) != 1 || responses[0].StatusCode != http.StatusFound {
		t.Fatalf("redirect response: %+v", responses)
	}
	if contacted.Load() != 0 {
		t.Fatal("proxy followed visitor redirect")
	}
}

func TestLegacyProxyRejectsDestinationReplacement(t *testing.T) {
	c := legacyTestClient("127.0.0.1:80")
	for _, path := range []string{"@attacker.example/private", "http://attacker.example/private"} {
		c.handleHTTPRequest(tunnel.Message{ID: "request", Method: http.MethodGet, Path: path})
		responses := c.ctrlQueue.PopAll()
		if len(responses) != 1 || responses[0].StatusCode != http.StatusBadGateway {
			t.Fatalf("invalid target result: %+v", responses)
		}
	}
}

func TestLegacyProxyReportsConnectionFailure(t *testing.T) {
	c := legacyTestClient("127.0.0.1:0")
	c.handleHTTPRequest(tunnel.Message{ID: "request", Method: http.MethodGet, Path: "/"})
	responses := c.ctrlQueue.PopAll()
	if len(responses) != 1 || responses[0].StatusCode != http.StatusBadGateway {
		t.Fatalf("missing failure response: %+v", responses)
	}
}
