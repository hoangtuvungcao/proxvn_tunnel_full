package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"proxvn/backend/internal/tunnel"
)

const (
	publicMCPEndpoint = "/mcp"
	publicMCPCardPath = "/mcp/server-card"
	maxPublicMCPBody  = 64 << 10
	publicMCPSchema   = "https://static.modelcontextprotocol.io/schemas/v1/server-card.schema.json"
)

var publicMCPVersions = []string{"2025-06-18"}

// This public server only reads published documentation. Tunnel management
// remains in the separately installed `proxvn mcp` stdio server.
func (st *staticSite) publicMCPName() string {
	labels := strings.Split(strings.ToLower(st.s.siteDomain()), ".")
	for left, right := 0, len(labels)-1; left < right; left, right = left+1, right-1 {
		labels[left], labels[right] = labels[right], labels[left]
	}
	return strings.Join(labels, ".") + "/proxvn-docs"
}

func (st *staticSite) serveMCPDiscovery(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != publicMCPCardPath && r.URL.Path != "/.well-known/mcp/server-card.json" {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, If-None-Match")
	w.Header().Set("Access-Control-Expose-Headers", "ETag")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return true
	}

	base := "https://" + st.s.siteDomain()
	card := map[string]any{
		"$schema":     publicMCPSchema,
		"name":        st.publicMCPName(),
		"version":     tunnel.Version,
		"title":       "ProxVN Documentation",
		"description": "Search public ProxVN documentation and get installation and tunneling guides.",
		"websiteUrl":  base + "/docs/mcp",
		"remotes": []map[string]any{{
			"type":                      "streamable-http",
			"url":                       base + publicMCPEndpoint,
			"supportedProtocolVersions": publicMCPVersions,
		}},
	}
	// Older discovery clients look for the pre-standardization fields at the
	// well-known URL. Keep these accurate compatibility fields off the current
	// canonical card, whose capabilities are discovered by live initialization.
	contentType := "application/mcp-server-card+json; charset=utf-8"
	if r.URL.Path != publicMCPCardPath {
		card["serverInfo"] = st.publicMCPServerInfo()
		card["transport"] = map[string]string{"type": "streamable-http", "endpoint": base + publicMCPEndpoint}
		card["capabilities"] = map[string]any{"tools": map[string]any{}}
		contentType = "application/json; charset=utf-8"
	}
	writeJSONDocument(w, r, contentType, "public, max-age=300", card)
	return true
}

func (st *staticSite) publicMCPServerInfo() map[string]string {
	return map[string]string{"name": st.publicMCPName(), "version": tunnel.Version}
}

type publicMCPRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// servePublicMCP implements stateless Streamable HTTP using JSON responses;
// unsolicited SSE streams and session allocation are intentionally optional.
func (st *staticSite) servePublicMCP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if origins := r.Header.Values("Origin"); len(origins) > 0 {
		if len(origins) != 1 || !strings.EqualFold(origins[0], "https://"+st.s.siteDomain()) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		addVaryHeader(w.Header(), "Origin")
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return
	}
	if !publicMCPAccepts(r, "application/json") || !publicMCPAccepts(r, "text/event-stream") {
		http.Error(w, "Accept must include application/json and text/event-stream", http.StatusNotAcceptable)
		return
	}
	version := r.Header.Get("MCP-Protocol-Version")
	if version == "" {
		version = "2025-03-26"
	}
	if r.Header.Get("MCP-Protocol-Version") != "" && !publicMCPSupportsVersion(version) {
		publicMCPError(w, http.StatusBadRequest, nil, -32600, "Unsupported MCP protocol version")
		return
	}
	if r.ContentLength > maxPublicMCPBody {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxPublicMCPBody+1))
	if len(body) > maxPublicMCPBody {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	if err != nil {
		http.Error(w, "could not read request", http.StatusBadRequest)
		return
	}
	if !utf8.Valid(body) || !json.Valid(body) {
		publicMCPError(w, http.StatusBadRequest, nil, -32700, "Parse error")
		return
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields == nil || !publicMCPExactFields(fields) {
		publicMCPError(w, http.StatusBadRequest, nil, -32600, "Invalid Request")
		return
	}
	// Decode exact wire names: encoding/json's struct field matching also
	// accepts case variants, while JSON-RPC field names are case sensitive.
	req := publicMCPRequest{ID: fields["id"], Params: fields["params"]}
	if json.Unmarshal(fields["jsonrpc"], &req.JSONRPC) != nil || json.Unmarshal(fields["method"], &req.Method) != nil ||
		req.JSONRPC != "2.0" || req.Method == "" || fields["result"] != nil || fields["error"] != nil ||
		(req.ID != nil && !publicMCPValidID(req.ID)) ||
		(req.Params != nil && !publicMCPIsObject(req.Params)) {
		publicMCPError(w, http.StatusBadRequest, nil, -32600, "Invalid Request")
		return
	}
	// Initialize negotiates its version in the body. Subsequent requests need
	// the negotiated HTTP header: its legacy default permits batches, which
	// this single-message server does not support.
	if req.Method != "initialize" && !publicMCPSupportsVersion(version) {
		publicMCPError(w, http.StatusBadRequest, req.ID, -32600, "Unsupported MCP protocol version")
		return
	}
	if req.ID == nil {
		// Notifications have no response and never invoke a tool.
		w.WriteHeader(http.StatusAccepted)
		return
	}

	result, rpcCode, rpcMessage := st.publicMCPCall(req, &version)
	if rpcCode != 0 {
		publicMCPError(w, http.StatusOK, req.ID, rpcCode, rpcMessage)
		return
	}
	w.Header().Set("MCP-Protocol-Version", version)
	publicMCPJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
}

func publicMCPAccepts(r *http.Request, wanted string) bool {
	for _, header := range r.Header.Values("Accept") {
		for _, part := range strings.Split(header, ",") {
			mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(part))
			if err != nil || mediaType != wanted {
				continue
			}
			if value, ok := params["q"]; ok {
				quality, err := strconv.ParseFloat(value, 64)
				if err != nil || !(quality > 0 && quality <= 1) {
					continue
				}
			}
			return true
		}
	}
	return false
}

func publicMCPSupportsVersion(version string) bool {
	for _, supported := range publicMCPVersions {
		if supported == version {
			return true
		}
	}
	return false
}

func publicMCPIsObject(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '{'
}

func publicMCPExactFields(fields map[string]json.RawMessage) bool {
	for key := range fields {
		for _, name := range []string{"jsonrpc", "id", "method", "params", "result", "error"} {
			if key != name && strings.EqualFold(key, name) {
				return false
			}
		}
	}
	return true
}

func publicMCPValidID(raw json.RawMessage) bool {
	var id any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&id) != nil {
		return false
	}
	switch value := id.(type) {
	case string:
		return true
	case json.Number:
		return !strings.ContainsAny(value.String(), ".eE")
	default:
		return false
	}
}

func publicMCPJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func publicMCPError(w http.ResponseWriter, status int, id json.RawMessage, code int, message string) {
	publicMCPJSON(w, status, map[string]any{
		"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": code, "message": message},
	})
}

func (st *staticSite) publicMCPCall(req publicMCPRequest, version *string) (any, int, string) {
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string          `json:"protocolVersion"`
			Capabilities    json.RawMessage `json:"capabilities"`
			ClientInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		if json.Unmarshal(req.Params, &params) != nil || params.ProtocolVersion == "" ||
			!publicMCPIsObject(params.Capabilities) || params.ClientInfo.Name == "" || params.ClientInfo.Version == "" {
			return nil, -32602, "Invalid initialization parameters"
		}
		*version = params.ProtocolVersion
		if !publicMCPSupportsVersion(*version) {
			*version = publicMCPVersions[0]
		}
		return map[string]any{
			"protocolVersion": *version,
			"serverInfo":      st.publicMCPServerInfo(),
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"instructions":    "Use search_docs to find public ProxVN guides and docs_index for documentation links.",
		}, 0, ""
	case "ping":
		return map[string]any{}, 0, ""
	case "tools/list":
		var params struct {
			Cursor string `json:"cursor"`
		}
		if req.Params != nil && (json.Unmarshal(req.Params, &params) != nil || params.Cursor != "") {
			return nil, -32602, "Invalid pagination cursor"
		}
		return map[string]any{"tools": publicMCPTools()}, 0, ""
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(req.Params, &params) != nil || params.Name == "" ||
			(params.Arguments != nil && !publicMCPIsObject(params.Arguments)) {
			return nil, -32602, "Invalid tool parameters"
		}
		if params.Arguments == nil {
			params.Arguments = json.RawMessage("{}")
		}
		var text string
		switch params.Name {
		case "search_docs":
			var args struct {
				Query string `json:"query"`
			}
			decoder := json.NewDecoder(bytes.NewReader(params.Arguments))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&args) != nil || strings.TrimSpace(args.Query) == "" || utf8.RuneCountInString(args.Query) > 120 {
				return nil, -32602, "query must contain 1 to 120 characters"
			}
			text = st.agentSearchMarkdown(args.Query)
		case "docs_index":
			var args struct{}
			decoder := json.NewDecoder(bytes.NewReader(params.Arguments))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&args) != nil {
				return nil, -32602, "docs_index accepts no arguments"
			}
			base := "https://" + st.s.siteDomain()
			text = fmt.Sprintf("# ProxVN documentation\n\n- [Quick start](%s/docs/)\n- [Complete Markdown index](%s/llms.txt)\n- [Client guide](%s/docs/client.md)\n- [SSH tunnels](%s/docs/ssh.md)\n- [MCP setup](%s/docs/mcp.md)\n- [Tài liệu tiếng Việt](%s/vi/docs/)\n", base, base, base, base, base, base)
		default:
			return nil, -32602, "Unknown tool"
		}
		return map[string]any{
			"content": []map[string]string{{"type": "text", "text": text}},
			"isError": false,
		}, 0, ""
	default:
		return nil, -32601, "Method not found"
	}
}

func publicMCPTools() []map[string]any {
	annotations := map[string]bool{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}
	return []map[string]any{
		{
			"name": "search_docs", "description": "Search published ProxVN documentation and guides by keyword.",
			"inputSchema": map[string]any{
				"type": "object", "additionalProperties": false, "required": []string{"query"},
				"properties": map[string]any{"query": map[string]any{"type": "string", "minLength": 1, "maxLength": 120}},
			},
			"annotations": annotations,
		},
		{
			"name": "docs_index", "description": "Get links to the public ProxVN documentation and its Markdown index.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
			"annotations": annotations,
		},
	}
}
