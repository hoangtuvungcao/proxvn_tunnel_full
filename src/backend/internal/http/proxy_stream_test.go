package http

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type localTestSession struct {
	target string
}

func (s *localTestSession) GetID() string         { return "local-test" }
func (s *localTestSession) GetKey() string        { return "test-key" }
func (s *localTestSession) LocalTarget() string   { return s.target }
func (s *localTestSession) Done() <-chan struct{} { return nil }
func (s *localTestSession) OpenStream(ctx context.Context) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "tcp", s.target)
}

func proxyTestFront(t *testing.T, upstream *httptest.Server) *httptest.Server {
	t.Helper()
	proxy := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	session := &localTestSession{target: upstream.Listener.Addr().String()}
	if err := proxy.RegisterClient("stream", session); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { proxy.UnregisterClient("stream", session) })
	front := httptest.NewServer(http.HandlerFunc(proxy.handleRequest))
	t.Cleanup(front.Close)
	return front
}

func TestProxyStreamsUploadBeforeBodyCompletes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	prefix := "first upload bytes"
	const restSize = 8 << 20
	seenPrefix := make(chan error, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first := make([]byte, len(prefix))
		_, err := io.ReadFull(r.Body, first)
		if err == nil && string(first) != prefix {
			err = io.ErrUnexpectedEOF
		}
		seenPrefix <- err
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil || n != restSize {
			http.Error(w, "incomplete upload", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(upstream.Close)
	front := proxyTestFront(t, upstream)

	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	releaseUpload := make(chan struct{})
	go func() {
		if _, err := io.WriteString(writer, prefix); err != nil {
			return
		}
		select {
		case <-releaseUpload:
		case <-ctx.Done():
			return
		}
		block := make([]byte, 32<<10)
		for written := 0; written < restSize; written += len(block) {
			if _, err := writer.Write(block); err != nil {
				return
			}
		}
		_ = writer.Close()
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, front.URL+"/upload", reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "stream.example.test"
	response := make(chan error, 1)
	go func() {
		res, err := front.Client().Do(req)
		if err == nil {
			_, err = io.Copy(io.Discard, res.Body)
			_ = res.Body.Close()
			if err == nil && res.StatusCode != http.StatusNoContent {
				err = io.ErrUnexpectedEOF
			}
		}
		response <- err
	}()
	select {
	case err := <-seenPrefix:
		if err != nil {
			t.Fatalf("upstream could not read upload prefix: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("proxy buffered the upload instead of forwarding its prefix")
	}
	close(releaseUpload)
	select {
	case err := <-response:
		if err != nil {
			t.Fatalf("large upload failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("large upload did not complete")
	}
}

func TestProxyFlushesServerSentEventsBeforeResponseCompletes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const firstEvent = "data: first\n\n"
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, firstEvent)
		w.(http.Flusher).Flush()
		select {
		case <-release:
			_, _ = io.WriteString(w, "data: second\n\n")
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(upstream.Close)
	front := proxyTestFront(t, upstream)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, front.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "stream.example.test"
	res, err := front.Client().Do(req)
	if err != nil {
		t.Fatalf("SSE headers were not flushed: %v", err)
	}
	defer res.Body.Close()
	first := make([]byte, len(firstEvent))
	if _, err := io.ReadFull(res.Body, first); err != nil || string(first) != firstEvent {
		t.Fatalf("SSE event was not forwarded while upstream remained open: %q (%v)", first, err)
	}
	close(release)
	rest, err := io.ReadAll(res.Body)
	if err != nil || string(rest) != "data: second\n\n" {
		t.Fatalf("SSE continuation failed: %q (%v)", rest, err)
	}
}

func TestProxyPreservesBidirectionalWebSocketUpgrade(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	upgrader := websocket.Upgrader{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		kind, payload, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(kind, payload)
		}
	}))
	t.Cleanup(upstream.Close)
	front := proxyTestFront(t, upstream)
	conn, response, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(front.URL, "http")+"/socket", http.Header{"Host": {"stream.example.test"}})
	if err != nil {
		if response != nil {
			_ = response.Body.Close()
		}
		t.Fatalf("WebSocket upgrade failed: %v", err)
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetReadDeadline(deadline)
	_ = conn.SetWriteDeadline(deadline)
	payload := bytes.Repeat([]byte("websocket message "), 16384)
	if err := conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
		t.Fatal(err)
	}
	kind, received, err := conn.ReadMessage()
	if err != nil || kind != websocket.BinaryMessage || !bytes.Equal(received, payload) {
		t.Fatalf("bidirectional WebSocket traffic failed: kind=%d length=%d err=%v", kind, len(received), err)
	}
}

func TestTunnelConcurrencyBoundIsReleasedAfterStreamingResponse(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hold" {
			close(started)
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	session := &localTestSession{target: upstream.Listener.Addr().String()}
	if err := p.RegisterClient("stream", session); err != nil {
		t.Fatal(err)
	}
	defer p.UnregisterClient("stream", session)
	p.subdomains["stream"].active = make(chan struct{}, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	first := httptest.NewRequest(http.MethodGet, "https://stream.example.test/hold", nil).WithContext(ctx)
	first.RemoteAddr = "203.0.113.1:1"
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.handleRequest(httptest.NewRecorder(), first)
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("first tunnel request never reached upstream")
	}
	second := httptest.NewRequest(http.MethodGet, "https://stream.example.test/", nil).WithContext(ctx)
	second.RemoteAddr = "203.0.113.2:2"
	w := httptest.NewRecorder()
	p.handleRequest(w, second)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("excess tunnel work reached upstream: %d", w.Code)
	}
	unblock()
	<-done
	w = httptest.NewRecorder()
	p.handleRequest(w, second)
	if w.Code != http.StatusNoContent || p.RequestCount("stream") != 2 {
		t.Fatalf("tunnel did not recover: status=%d requests=%d", w.Code, p.RequestCount("stream"))
	}
}

func TestTunnelReceivesOnlyValidatedVisitorIdentity(t *testing.T) {
	seen := make(chan http.Header, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Clone()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, nil, nil)
	session := &localTestSession{target: upstream.Listener.Addr().String()}
	if err := p.RegisterClient("stream", session); err != nil {
		t.Fatal(err)
	}
	defer p.UnregisterClient("stream", session)
	r := httptest.NewRequest(http.MethodGet, "https://stream.example.test/", nil)
	r.RemoteAddr = "203.0.113.10:1234"
	for _, name := range []string{RealIPHeader, "Forwarded", "X-Forwarded-For", "X-Real-IP", "CF-Connecting-IP", "CF-Connecting-IPv6", "True-Client-IP", "X-Client-IP", "X-Original-Forwarded-For"} {
		r.Header.Set(name, "127.0.0.1")
	}
	r.Header.Set("Connection", "X-Proxvn-Real-Ip, X-Real-IP")
	w := httptest.NewRecorder()
	p.handleRequest(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("proxy returned %d", w.Code)
	}
	h := <-seen
	for _, name := range []string{"X-Forwarded-For", "X-Real-IP"} {
		if h.Get(name) != "203.0.113.10" {
			t.Errorf("%s = %q, want validated visitor", name, h.Get(name))
		}
	}
	for _, name := range []string{RealIPHeader, "Forwarded", "CF-Connecting-IP", "CF-Connecting-IPv6", "True-Client-IP", "X-Client-IP", "X-Original-Forwarded-For"} {
		if h.Get(name) != "" {
			t.Errorf("untrusted identity header leaked to tunnel: %s=%q", name, h.Get(name))
		}
	}
}
