package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"proxvn/backend/internal/tunnel"
)

func publicMCPTestRequest(st *staticSite, body string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, publicMCPEndpoint, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("MCP-Protocol-Version", publicMCPVersions[0])
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	st.servePublicMCP(w, r)
	return w
}

func publicMCPTestJSON(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var response map[string]any
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil {
		t.Fatalf("MCP returned %d %s", w.Code, w.Body.String())
	}
	return response
}

func TestPublicMCPCardMatchesLiveServer(t *testing.T) {
	st := newTestStaticSite(t)
	for _, cardPath := range []string{publicMCPCardPath, "/.well-known/mcp/server-card.json"} {
		t.Run(cardPath, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, cardPath, nil)
			r.Host = "untrusted.example"
			w := httptest.NewRecorder()
			if !st.serveMCPDiscovery(w, r) {
				t.Fatal("card route was not handled")
			}
			card := publicMCPTestJSON(t, w)
			contentType := "application/mcp-server-card+json"
			if cardPath != publicMCPCardPath {
				contentType = "application/json"
			}
			if card["$schema"] != publicMCPSchema || card["name"] != "com.example/proxvn-docs" || card["version"] != tunnel.Version ||
				!strings.HasPrefix(w.Header().Get("Content-Type"), contentType) || w.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Fatalf("invalid public card: %v headers=%v", card, w.Header())
			}
			remote := card["remotes"].([]any)[0].(map[string]any)
			if remote["type"] != "streamable-http" || remote["url"] != "https://example.com/mcp" {
				t.Fatalf("advertised transport is wrong: %v", remote)
			}
			if versions := remote["supportedProtocolVersions"].([]any); len(versions) != 1 || versions[0] != "2025-06-18" {
				t.Fatalf("card advertises a protocol with unsupported batching: %v", versions)
			}
			if cardPath == publicMCPCardPath && (card["serverInfo"] != nil || card["capabilities"] != nil || card["transport"] != nil) {
				t.Fatal("canonical card includes obsolete negotiation fields")
			}
			if cardPath != publicMCPCardPath && card["serverInfo"].(map[string]any)["name"] != card["name"] {
				t.Fatal("compatibility identity differs from canonical identity")
			}

			initialize := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`, nil)
			result := publicMCPTestJSON(t, initialize)["result"].(map[string]any)
			serverInfo := result["serverInfo"].(map[string]any)
			if serverInfo["name"] != card["name"] || serverInfo["version"] != card["version"] || result["protocolVersion"] != "2025-06-18" {
				t.Fatalf("card does not match live initialization: %v", result)
			}
			if initialize.Header().Get("Mcp-Session-Id") != "" || initialize.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("read-only public server allocated a session or became cacheable")
			}
			for _, version := range remote["supportedProtocolVersions"].([]any) {
				ping := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, map[string]string{"MCP-Protocol-Version": version.(string)})
				if got := publicMCPTestJSON(t, ping); got["error"] != nil {
					t.Fatalf("advertised version is unsupported: %v", got)
				}
			}

			conditional := httptest.NewRequest(http.MethodGet, cardPath, nil)
			conditional.Header.Set("If-None-Match", w.Header().Get("ETag"))
			unchanged := httptest.NewRecorder()
			st.serveMCPDiscovery(unchanged, conditional)
			if w.Header().Get("ETag") == "" || unchanged.Code != http.StatusNotModified || unchanged.Body.Len() != 0 {
				t.Fatalf("card cache validators failed: %d %v", unchanged.Code, unchanged.Header())
			}
			head := httptest.NewRecorder()
			st.serveMCPDiscovery(head, httptest.NewRequest(http.MethodHead, cardPath, nil))
			if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("ETag") != w.Header().Get("ETag") {
				t.Fatalf("HEAD differs from GET: %d %v", head.Code, head.Header())
			}
		})
	}
	unknown := httptest.NewRecorder()
	if st.serveMCPDiscovery(unknown, httptest.NewRequest(http.MethodGet, "/private/server-card", nil)) {
		t.Fatal("card handler consumed an unrelated path")
	}
}

func TestPublicMCPToolsOnlyExposePublishedDocumentation(t *testing.T) {
	st := newDiscoveryBlogSite(t)
	writeStaticFixture(t, st, "docs/ssh.html", `<html><head><meta name="description" content="SSH tunnel guide"></head><body><main><h1>SSH tunnels</h1></main></body></html>`)
	discoveryPost(t, st, "en", "ssh-public", "published")
	discoveryPost(t, st, "en", "ssh-private-draft", "draft")
	listed := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil)
	tools := publicMCPTestJSON(t, listed)["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 2 {
		t.Fatalf("unexpected public tools: %v", tools)
	}
	for _, item := range tools {
		tool := item.(map[string]any)
		if tool["name"] != "search_docs" && tool["name"] != "docs_index" {
			t.Fatalf("public server advertises a non-documentation tool: %v", tool)
		}
		if tool["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Fatalf("public tool is not marked read-only: %v", tool)
		}
	}
	search := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":"search","method":"tools/call","params":{"name":"search_docs","arguments":{"query":"ssh"}}}`, nil)
	result := publicMCPTestJSON(t, search)["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	if result["isError"] != false || !strings.Contains(text, "https://example.com/docs/ssh") || !strings.Contains(text, "ssh-public") || strings.Contains(text, "ssh-private-draft") {
		t.Fatalf("public search exposed wrong content: %v", result)
	}
	index := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"docs_index"}}`, nil)
	if body := index.Body.String(); !strings.Contains(body, "https://example.com/llms.txt") || strings.Contains(body, "localhost") {
		t.Fatalf("index did not return public documentation links: %s", body)
	}

	for _, params := range []string{
		`{"name":"start_tunnel","arguments":{"port":3000}}`,
		`{"name":"search_docs","arguments":{"query":"ssh","path":"/etc/passwd"}}`,
		`{"name":"search_docs","arguments":{"query":""}}`,
		`{"name":"search_docs","arguments":{"query":123}}`,
		`{"name":"search_docs","arguments":{}}`,
		`{"name":"search_docs","arguments":{"query":"` + strings.Repeat("a", 121) + `"}}`,
		`{"name":"docs_index","arguments":{"url":"http://localhost"}}`,
		`{"name":"docs_index","arguments":null}`,
	} {
		w := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":`+params+`}`, nil)
		response := publicMCPTestJSON(t, w)
		if response["error"] == nil || response["error"].(map[string]any)["code"] != float64(-32602) {
			t.Fatalf("unsafe or invalid arguments were accepted: %s => %s", params, w.Body.String())
		}
	}
}

func TestPublicMCPRejectsInvalidTransportRequests(t *testing.T) {
	st := newTestStaticSite(t)
	valid := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	for _, test := range []struct {
		name    string
		body    string
		headers map[string]string
		status  int
	}{
		{"missing content type", valid, map[string]string{"Content-Type": ""}, http.StatusUnsupportedMediaType},
		{"form content type", valid, map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		{"missing accept", valid, map[string]string{"Accept": ""}, http.StatusNotAcceptable},
		{"JSON only accept", valid, map[string]string{"Accept": "application/json"}, http.StatusNotAcceptable},
		{"SSE disabled", valid, map[string]string{"Accept": "application/json, text/event-stream;q=0"}, http.StatusNotAcceptable},
		{"invalid quality", valid, map[string]string{"Accept": "application/json, text/event-stream;q=NaN"}, http.StatusNotAcceptable},
		{"cross origin", valid, map[string]string{"Origin": "https://other.example"}, http.StatusForbidden},
		{"spoofed host origin", valid, map[string]string{"Origin": "https://example.com.evil.test"}, http.StatusForbidden},
		{"insecure origin", valid, map[string]string{"Origin": "http://example.com"}, http.StatusForbidden},
		{"null origin", valid, map[string]string{"Origin": "null"}, http.StatusForbidden},
		{"unknown protocol", valid, map[string]string{"MCP-Protocol-Version": "2099-01-01"}, http.StatusBadRequest},
		{"malformed JSON", `{`, nil, http.StatusBadRequest},
		{"invalid UTF-8", `{"jsonrpc":"2.0","id":"` + string([]byte{0xff}) + `","method":"ping"}`, nil, http.StatusBadRequest},
		{"batch", `[` + valid + `]`, nil, http.StatusBadRequest},
		{"trailing message", valid + valid, nil, http.StatusBadRequest},
		{"null message", `null`, nil, http.StatusBadRequest},
		{"null ID", `{"jsonrpc":"2.0","id":null,"method":"ping"}`, nil, http.StatusBadRequest},
		{"fractional ID", `{"jsonrpc":"2.0","id":1.5,"method":"ping"}`, nil, http.StatusBadRequest},
		{"exponential ID", `{"jsonrpc":"2.0","id":1e5,"method":"ping"}`, nil, http.StatusBadRequest},
		{"boolean ID", `{"jsonrpc":"2.0","id":true,"method":"ping"}`, nil, http.StatusBadRequest},
		{"object ID", `{"jsonrpc":"2.0","id":{},"method":"ping"}`, nil, http.StatusBadRequest},
		{"invalid JSONRPC", `{"jsonrpc":"1.0","id":1,"method":"ping"}`, nil, http.StatusBadRequest},
		{"case-insensitive field names", `{"JSONRPC":"2.0","ID":1,"METHOD":"ping"}`, nil, http.StatusBadRequest},
		{"wrong ID case", `{"jsonrpc":"2.0","ID":1,"method":"ping"}`, nil, http.StatusBadRequest},
		{"ambiguous method case", `{"jsonrpc":"2.0","id":1,"method":"ping","Method":"tools/list"}`, nil, http.StatusBadRequest},
		{"non-object params", `{"jsonrpc":"2.0","id":1,"method":"ping","params":[]}`, nil, http.StatusBadRequest},
		{"mixed response", `{"jsonrpc":"2.0","id":1,"method":"ping","result":{}}`, nil, http.StatusBadRequest},
		{"too large", strings.Repeat(" ", maxPublicMCPBody) + valid, nil, http.StatusRequestEntityTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := publicMCPTestRequest(st, test.body, test.headers)
			if w.Code != test.status || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("got %d, want %d: %s", w.Code, test.status, w.Body.String())
			}
		})
	}
	chunked := httptest.NewRequest(http.MethodPost, publicMCPEndpoint, strings.NewReader(strings.Repeat(" ", maxPublicMCPBody+1)))
	chunked.ContentLength = -1
	chunked.Header.Set("Content-Type", "application/json")
	chunked.Header.Set("Accept", "application/json, text/event-stream")
	chunked.Header.Set("MCP-Protocol-Version", publicMCPVersions[0])
	w := httptest.NewRecorder()
	st.servePublicMCP(w, chunked)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked oversized body bypassed limit: %d", w.Code)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodDelete} {
		w := httptest.NewRecorder()
		st.servePublicMCP(w, httptest.NewRequest(method, publicMCPEndpoint, nil))
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "POST" {
			t.Fatalf("unsupported transport method %s returned %d %v", method, w.Code, w.Header())
		}
	}
}

func TestPublicMCPNotificationsAndProtocolNegotiation(t *testing.T) {
	st := newTestStaticSite(t)
	notification := publicMCPTestRequest(st, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil)
	if notification.Code != http.StatusAccepted || notification.Body.Len() != 0 {
		t.Fatalf("notification returned a response: %d %s", notification.Code, notification.Body.String())
	}
	initialize := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":9007199254740993,"method":"initialize","params":{"protocolVersion":"2099-01-01","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`, map[string]string{"MCP-Protocol-Version": ""})
	if result := publicMCPTestJSON(t, initialize)["result"].(map[string]any); result["protocolVersion"] != publicMCPVersions[0] || !strings.Contains(initialize.Body.String(), `"id":9007199254740993`) {
		t.Fatalf("initialization did not negotiate a supported version or preserve ID: %s", initialize.Body.String())
	}
	valid := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":"ping","method":"ping"}`, map[string]string{"Origin": "https://example.com", "Content-Type": "application/json; charset=utf-8", "Accept": "application/json;q=0.9, text/event-stream;q=0.5"})
	if valid.Code != http.StatusOK || valid.Header().Get("MCP-Protocol-Version") != publicMCPVersions[0] {
		t.Fatalf("same-origin request or negotiated protocol failed: %d %s", valid.Code, valid.Body.String())
	}
	missingVersion := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, map[string]string{"MCP-Protocol-Version": ""})
	if missingVersion.Code != http.StatusBadRequest {
		t.Fatalf("subsequent request without negotiated protocol was accepted: %d", missingVersion.Code)
	}
	unknown := publicMCPTestRequest(st, `{"jsonrpc":"2.0","id":"unknown","method":"resources/list"}`, nil)
	if errorInfo := publicMCPTestJSON(t, unknown)["error"].(map[string]any); errorInfo["code"] != float64(-32601) {
		t.Fatalf("unknown method was not rejected: %s", unknown.Body.String())
	}
}

func TestPublicMCPNotificationsDoNotInvokeTools(t *testing.T) {
	// Calling either tool would dereference the site. A notification must be
	// acknowledged without touching the site or doing its requested work.
	var absentSite *staticSite
	for _, tool := range []string{"search_docs", "docs_index"} {
		w := publicMCPTestRequest(absentSite, `{"jsonrpc":"2.0","method":"tools/call","params":{"name":"`+tool+`","arguments":{"query":"ssh"}}}`, nil)
		if w.Code != http.StatusAccepted || w.Body.Len() != 0 {
			t.Fatalf("tool notification was executed or answered: %d %s", w.Code, w.Body.String())
		}
	}
}

func TestPublicMCPStaticRoutesSupportProtocolMethods(t *testing.T) {
	st := newTestStaticSite(t)
	for _, path := range []string{publicMCPCardPath, "/.well-known/mcp/server-card.json"} {
		card := serveStatic(st, http.MethodGet, path)
		if card.Code != http.StatusOK || !strings.Contains(card.Body.String(), `"streamable-http"`) {
			t.Fatalf("static site did not route card %s: %d %s", path, card.Code, card.Body.String())
		}
		preflight := serveStatic(st, http.MethodOptions, path)
		if preflight.Code != http.StatusNoContent || preflight.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Fatalf("static site blocked card preflight %s: %d %v", path, preflight.Code, preflight.Header())
		}
	}
	r := httptest.NewRequest(http.MethodPost, publicMCPEndpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("MCP-Protocol-Version", "2025-06-18")
	w := httptest.NewRecorder()
	st.ServeHTTP(w, r)
	if response := publicMCPTestJSON(t, w); response["result"] == nil {
		t.Fatalf("static site blocked MCP POST: %s", w.Body.String())
	}
}
