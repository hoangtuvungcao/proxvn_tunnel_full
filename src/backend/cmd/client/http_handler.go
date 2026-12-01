package main

import (
	"bytes"
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"proxvn/backend/internal/tunnel"
)

// legacyHTTPClient is shared so connections are pooled (a new Transport per
// request leaked idle connections). Only used by servers older than v8.
var legacyHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
	// A reverse proxy returns redirects to the visitor; following them here
	// can unexpectedly contact another host with a visitor's request.
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		// Local dev servers often use self-signed certs; the hop is loopback.
		// #nosec G402
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     60 * time.Second,
	},
}

// handleHTTPRequest handles an HTTP request from the server
func (c *client) handleHTTPRequest(msg tunnel.Message) {
	if c.protocol != "http" {
		log.Printf("[client] Received HTTP request but not in HTTP mode")
		return
	}

	// Determine scheme based on port
	scheme := "http"
	if strings.HasSuffix(c.localAddr, ":443") {
		scheme = "https"
	}

	// Parse only an origin-form request target. Concatenating raw input after
	// host:port would let a target such as @other-host replace the destination.
	path, err := url.ParseRequestURI(msg.Path)
	if err != nil || path.IsAbs() || path.Host != "" || (!strings.HasPrefix(msg.Path, "/") && msg.Path != "*") {
		c.sendHTTPError(msg.ID, http.StatusBadGateway, "invalid local request target")
		return
	}
	target := &url.URL{Scheme: scheme, Host: c.localAddr, Path: path.Path, RawPath: path.RawPath, RawQuery: path.RawQuery}
	req, err := http.NewRequest(msg.Method, target.String(), bytes.NewReader(msg.Body))
	if err != nil {
		c.sendHTTPError(msg.ID, http.StatusBadGateway, err.Error())
		return
	}

	// Set headers
	for key, value := range msg.Headers {
		req.Header.Set(key, value)
	}

	// CRITICAL: Rewrite Host header to local address to ensure correct VirtualHost matching
	// Otherwise Apache/Nginx might serve default content if they don't recognize the public subdomain
	// Force "localhost" if targeting local loopback to match browser behavior
	host, port, _ := net.SplitHostPort(c.localAddr)
	ip := net.ParseIP(host)
	if strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback()) {
		req.Host = "localhost"
		if port != "80" && port != "443" {
			req.Host = net.JoinHostPort("localhost", port)
		}
	} else {
		req.Host = c.localAddr
	}

	// Forward to local HTTP server
	// Skip SSL verification for local HTTPS targets (common for dev)
	// This is ACCEPTABLE because:
	// 1. Destination is localhost (not over network)
	// 2. Often used with self-signed certs in development
	// 3. No MITM risk since traffic doesn't leave the machine
	resp, err := legacyHTTPClient.Do(req)
	if err != nil {
		c.sendHTTPError(msg.ID, http.StatusBadGateway, "failed to connect to local service")
		return
	}
	defer resp.Body.Close()

	// Read response body
	const maxResponseBody = 32 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody+1))
	if err != nil {
		c.sendHTTPError(msg.ID, http.StatusBadGateway, "failed to read local response")
		return
	}
	if len(body) > maxResponseBody {
		c.sendHTTPError(msg.ID, http.StatusBadGateway, "local response exceeds legacy protocol limit")
		return
	}

	// Convert headers to map, preserving all values by joining with commas
	// This is important for headers like 'Dav' which can have multiple values
	headers := make(map[string]string)
	for key, values := range resp.Header {
		headers[key] = strings.Join(values, ", ")
	}

	// Send response back to server
	responseMsg := tunnel.Message{
		Type:       "http_response",
		ID:         msg.ID,
		StatusCode: resp.StatusCode,
		Headers:    headers,
		Body:       body,
	}

	if err := c.sendControlMessage(responseMsg); err != nil {
		return
	}

	// Update traffic stats
	atomic.AddUint64(&c.bytesDown, uint64(len(msg.Body)))
	atomic.AddUint64(&c.bytesUp, uint64(len(body)))

}

// sendHTTPError sends an error response back to server
func (c *client) sendHTTPError(requestID string, statusCode int, errorMsg string) {
	headers := make(map[string]string)
	headers["Content-Type"] = "text/plain"

	errorBody := []byte(errorMsg)

	responseMsg := tunnel.Message{
		Type:       "http_response",
		ID:         requestID,
		StatusCode: statusCode,
		Headers:    headers,
		Body:       errorBody,
	}

	if err := c.sendControlMessage(responseMsg); err != nil {
		_ = err
	}
}
