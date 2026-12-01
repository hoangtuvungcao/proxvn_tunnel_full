package http

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// API bodies are small and must finish arriving promptly. Set this at the
// native front-door writer, before framework wrappers obscure deadline support.
// Tunnel uploads, bodyless requests and CONNECT are excluded.
func limitAPIBodyRead(w http.ResponseWriter, r *http.Request, timeout time.Duration) func() {
	if (r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/")) || r.Body == nil || r.Body == http.NoBody {
		return func() {}
	}
	if r.Method == http.MethodConnect {
		return func() {}
	}
	controller := http.NewResponseController(w)
	if err := controller.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		// In-memory handlers and third-party writers may not expose deadlines.
		// The production net/http front door supports this operation directly.
		return func() {}
	}
	var once sync.Once
	clearAtEOF := func() {
		once.Do(func() { _ = controller.SetReadDeadline(time.Time{}) })
	}
	body := r.Body
	finish := func() {
		once.Do(func() {
			// Native net/http drains a small unread body after ServeHTTP. An
			// early rejection or read timeout must not turn that drain into an
			// unlimited read when the API deadline is cleared for keepalive.
			if r.ProtoMajor < 2 {
				_ = controller.SetReadDeadline(time.Now())
			}
			_ = body.Close()
			_ = controller.SetReadDeadline(time.Time{})
		})
	}
	// Clear as soon as the body is complete, rather than leaving a read timer
	// armed during a potentially long streaming response. The deferred clear
	// also covers handlers that reject a request without consuming its body.
	r.Body = &deadlineBody{ReadCloser: body, clear: clearAtEOF}
	return finish
}

type deadlineBody struct {
	io.ReadCloser
	clear func()
}

func (b *deadlineBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.clear()
	}
	return n, err
}
