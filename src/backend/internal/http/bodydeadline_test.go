package http

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
}

func (w *deadlineRecorder) SetReadDeadline(deadline time.Time) error {
	w.deadlines = append(w.deadlines, deadline)
	return nil
}

func TestFrontDoorLimitsOnlySiteAPIBodyReads(t *testing.T) {
	for _, tc := range []struct {
		name, method, url, body, upgrade string
		wantDeadline                     bool
	}{
		{"API POST", http.MethodPost, "https://example.test/api/auth/login", `{}`, "", true},
		{"API PUT", http.MethodPut, "https://example.test/api/profile", `{}`, "", true},
		{"API root", http.MethodPost, "https://example.test/api", `{}`, "", true},
		{"GET API with body", http.MethodGet, "https://example.test/api/events", `{}`, "", true},
		{"OPTIONS API with body", http.MethodOptions, "https://example.test/api/events", `{}`, "", true},
		{"bodyless GET API stream", http.MethodGet, "https://example.test/api/events", "", "", false},
		{"bodyless API POST", http.MethodPost, "https://example.test/api/action", "", "", false},
		{"non-API upload", http.MethodPost, "https://example.test/upload", `{}`, "", false},
		{"unrelated API prefix", http.MethodPost, "https://example.test/apiv2/upload", `{}`, "", false},
		{"tunnel API upload", http.MethodPost, "https://offline.example.test/api/upload", `{}`, "", false},
		{"fake POST upgrade cannot bypass", http.MethodPost, "https://example.test/api/auth/login", `{}`, "websocket", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
			p := NewHTTPProxyServer(nil, "example.test", "example.test", 443, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				if tc.wantDeadline && len(w.deadlines) != 1 {
					t.Errorf("body deadline was not armed before site handler: %v", w.deadlines)
				}
			}), nil)
			var body io.Reader
			if tc.body != "" {
				body = strings.NewReader(tc.body)
			}
			r := httptest.NewRequest(tc.method, tc.url, body)
			r.RemoteAddr = "203.0.113.1:1234"
			r.Header.Set("Upgrade", tc.upgrade)
			p.handleRequest(w, r)
			if tc.wantDeadline {
				if len(w.deadlines) != 3 || w.deadlines[0].IsZero() || !w.deadlines[len(w.deadlines)-1].IsZero() {
					t.Fatalf("body deadline was not cleared on return: %v", w.deadlines)
				}
			} else if len(w.deadlines) != 0 {
				t.Fatalf("stream/unrelated request received a body deadline: %v", w.deadlines)
			}
		})
	}
}

func TestAPIEarlyRejectionDoesNotDrainAnIncompleteBody(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer limitAPIBodyRead(w, r, time.Second)()
		http.Error(w, "payload rejected", http.StatusRequestEntityTooLarge)
	}))
	defer site.Close()
	conn, err := net.Dial("tcp", site.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	_, err = io.WriteString(conn, "POST /api/auth/login HTTP/1.1\r\nHost: example.test\r\nContent-Length: 16\r\n\r\n{")
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodPost})
	if err != nil {
		t.Fatalf("early rejection blocked draining attacker body: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d, want rejected payload", response.StatusCode)
	}
}

func TestAPIHTTP2EarlyRejectionDoesNotResetResponseStream(t *testing.T) {
	site := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Errorf("expected HTTP/2, got %s", r.Proto)
		}
		defer limitAPIBodyRead(w, r, time.Second)()
		http.Error(w, "payload rejected", http.StatusRequestEntityTooLarge)
	}))
	site.EnableHTTP2 = true
	site.StartTLS()
	defer site.Close()
	body, writer := io.Pipe()
	defer body.Close()
	defer writer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, site.URL+"/api/auth/login", body)
	if err != nil {
		t.Fatal(err)
	}
	r.ContentLength = 16
	response, err := site.Client().Do(r)
	if err != nil {
		t.Fatalf("early rejection reset HTTP/2 response stream: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d, want rejected payload", response.StatusCode)
	}
}

func TestAPIBodyDeadlineClearedAtEOFBeforeStreamingResponse(t *testing.T) {
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequest(http.MethodPost, "https://example.test/api/events", strings.NewReader(`{}`))
	clear := limitAPIBodyRead(w, r, time.Second)
	if _, err := io.ReadAll(r.Body); err != nil {
		t.Fatal(err)
	}
	if len(w.deadlines) != 2 || !w.deadlines[1].IsZero() {
		t.Fatalf("read timer remains armed after complete body: %v", w.deadlines)
	}
	clear()
	if len(w.deadlines) != 2 {
		t.Fatalf("deadline reset more than once: %v", w.deadlines)
	}
}

func TestAPISlowBodyReadTimesOut(t *testing.T) {
	readResult := make(chan error, 1)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer limitAPIBodyRead(w, r, 40*time.Millisecond)()
		_, err := io.Copy(io.Discard, r.Body)
		readResult <- err
		if err != nil {
			http.Error(w, "body timed out", http.StatusRequestTimeout)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer site.Close()
	conn, err := net.Dial("tcp", site.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	_, err = io.WriteString(conn, "POST /api/auth/login HTTP/1.1\r\nHost: example.test\r\nContent-Length: 16\r\n\r\n{")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-readResult:
		if networkErr, ok := err.(net.Error); !ok || !networkErr.Timeout() {
			t.Fatalf("incomplete API body did not time out: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("incomplete API body kept handler blocked")
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodPost})
	if err != nil {
		t.Fatalf("timeout response unreadable: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusRequestTimeout {
		t.Fatalf("status=%d, want timeout", response.StatusCode)
	}
}

func TestAPIBodyDeadlineDoesNotLeakAcrossKeepAlive(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer limitAPIBodyRead(w, r, 40*time.Millisecond)()
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			http.Error(w, err.Error(), http.StatusRequestTimeout)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer site.Close()
	conn, err := net.Dial("tcp", site.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	reader := bufio.NewReader(conn)
	_, err = io.WriteString(conn, "POST /api/profile HTTP/1.1\r\nHost: example.test\r\nContent-Length: 2\r\n\r\n{}")
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodPost})
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("first status=%d", response.StatusCode)
	}
	// The next request arrives after the previous body's deadline. A stale
	// read deadline would close this keepalive connection before it can arrive.
	time.Sleep(80 * time.Millisecond)
	_, err = io.WriteString(conn, "GET /api/events HTTP/1.1\r\nHost: example.test\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	response, err = http.ReadResponse(reader, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatalf("body deadline leaked into keepalive request: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("second status=%d", response.StatusCode)
	}
}
