package http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

// Several machines may serve one tunnel name when their sessions say so
// (Pooled). One is the primary and gets the traffic; the others stand by
// and take over when it leaves, stops answering or is full. Requests are
// not spread evenly on purpose: an app that keeps sessions in memory works
// unchanged.

const (
	standbyDialWait = 3 * time.Second  // for a stream while another machine could serve
	suspectFor      = 15 * time.Second // a machine that failed is asked again after this
)

// Pooled is implemented by sessions that may share their name. Sessions
// with the same non-empty key belong together, at most max at a time.
type Pooled interface {
	Pool() (key string, max int)
}

func poolOf(c ClientSession) (string, int) {
	if p, ok := c.(Pooled); ok {
		return p.Pool()
	}
	return "", 1
}

// joinPool adds a session to a name that is already served. p.mu is held.
func (p *HTTPProxyServer) joinPool(sub string, primary *tunnelRoute, client ClientSession) bool {
	key, most := poolOf(client)
	cur, _ := poolOf(primary.client)
	if key == "" || key != cur || 1+len(p.standby[sub]) >= most {
		return false
	}
	// a new slice: requests hold the old one without the lock
	p.standby[sub] = append(append([]*tunnelRoute(nil), p.standby[sub]...), p.newRoute(client))
	return true
}

// leavePool removes a client's route and puts the longest waiting standby
// in the place of a primary that left. p.mu is held.
func (p *HTTPProxyServer) leavePool(sub string, client ClientSession) *tunnelRoute {
	if cur := p.subdomains[sub]; cur != nil && cur.client == client {
		if rest := p.standby[sub]; len(rest) > 0 {
			p.subdomains[sub] = rest[0]
			p.setStandby(sub, rest[1:])
		} else {
			delete(p.subdomains, sub)
		}
		return cur
	}
	for i, route := range p.standby[sub] {
		if route.client == client {
			rest := append([]*tunnelRoute(nil), p.standby[sub][:i]...)
			p.setStandby(sub, append(rest, p.standby[sub][i+1:]...))
			return route
		}
	}
	return nil
}

func (p *HTTPProxyServer) setStandby(sub string, rest []*tunnelRoute) {
	if len(rest) == 0 {
		delete(p.standby, sub)
		return
	}
	p.standby[sub] = rest
}

// Sessions lists who serves a name, the primary first.
func (p *HTTPProxyServer) Sessions(sub string) []ClientSession {
	p.mu.RLock()
	defer p.mu.RUnlock()
	route := p.subdomains[sub]
	if route == nil {
		return nil
	}
	out := []ClientSession{route.client}
	for _, r := range p.standby[sub] {
		out = append(out, r.client)
	}
	return out
}

// Suspicion remembers that a machine failed to open a stream.
type Suspicion struct{ until atomic.Int64 }

// Raise: leave this machine alone for a while.
func (s *Suspicion) Raise() { s.until.Store(time.Now().Add(suspectFor).UnixNano()) }

// Clear: it works again.
func (s *Suspicion) Clear() {
	if s.until.Load() != 0 {
		s.until.Store(0)
	}
}

// Usable reports whether the machine should be asked first. Once the pause
// is over one caller gets to try it, the others keep using a standby until
// that one has the answer.
func (s *Suspicion) Usable() bool {
	u := s.until.Load()
	now := time.Now()
	return u == 0 || now.UnixNano() >= u && s.until.CompareAndSwap(u, now.Add(suspectFor).UnixNano())
}

// inOrder puts the usable routes first, each group primary first.
func inOrder(primary *tunnelRoute, standby []*tunnelRoute) []*tunnelRoute {
	if len(standby) == 0 {
		return []*tunnelRoute{primary}
	}
	out := make([]*tunnelRoute, 0, 1+len(standby))
	var late []*tunnelRoute
	for i := -1; i < len(standby); i++ {
		route := primary
		if i >= 0 {
			route = standby[i]
		}
		// the first usable one gets the request: leave the others' single
		// retry for when it is needed
		if len(out) > 0 || route.suspect.Usable() {
			out = append(out, route)
		} else {
			late = append(late, route)
		}
	}
	return append(out, late...)
}

// openError: the stream to the owner's app could not be opened, so nothing
// of the request has been sent.
type openError struct{ err error }

func (e *openError) Error() string { return e.err.Error() }
func (e *openError) Unwrap() error { return e.err }

// attempt is one try of a request that another machine could serve too.
type attempt struct {
	body   *onceBody
	failed bool
	state  atomic.Int32 // 0 waiting, 1 answered, 2 given up by watch
}

// Silent is implemented by sessions that know when their machine was last
// heard. A machine that lost power leaves its connections open: without
// this a request it had already taken would wait for the full timeout.
type Silent interface{ Silent() bool }

const silenceCheck = 2 * time.Second

var errMachineGone = errors.New("the machine went silent")

// watch gives a request up when its machine goes silent before it answered.
// Only for requests that may safely run twice.
func (a *attempt) watch(ctx context.Context, cancel context.CancelCauseFunc, s Silent) {
	t := time.NewTicker(silenceCheck)
	defer t.Stop()
	for a.state.Load() == 0 {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if s.Silent() && a.state.CompareAndSwap(0, 2) {
				cancel(errMachineGone)
				return
			}
		}
	}
}

// answered settles that the response came before the request was given up.
func (a *attempt) answered() bool {
	return a == nil || a.state.CompareAndSwap(0, 1) || a.state.Load() == 1
}

type attemptKey struct{}

func attemptFrom(ctx context.Context) *attempt {
	a, _ := ctx.Value(attemptKey{}).(*attempt)
	return a
}

// handOver reports whether the request may go to the next machine.
func (a *attempt) handOver(route *tunnelRoute, err error) bool {
	if a != nil && a.state.Load() == 2 {
		route.suspect.Raise()
		a.failed = true
		return true
	}
	var oe *openError
	if a == nil || !errors.As(err, &oe) || a.body != nil && a.body.read.Load() {
		return false
	}
	route.suspect.Raise()
	a.failed = true
	return true
}

// onceBody survives the Close of a failed attempt and knows whether any of
// it was read.
type onceBody struct {
	io.ReadCloser
	read atomic.Bool
}

func (b *onceBody) Read(p []byte) (int, error) {
	b.read.Store(true)
	return b.ReadCloser.Read(p)
}

func (b *onceBody) Close() error { return nil } // the server closes the real body

// servePool sends a request to the first machine that takes it.
func (p *HTTPProxyServer) servePool(w http.ResponseWriter, r *http.Request, sub, ip string, routes []*tunnelRoute) {
	var body *onceBody
	if len(routes) > 1 && r.Body != nil && r.Body != http.NoBody {
		body = &onceBody{ReadCloser: r.Body}
	}
	for i, route := range routes {
		select {
		case route.active <- struct{}{}:
		default:
			continue // full: the next one takes the overflow
		}
		req, try := r, (*attempt)(nil)
		if i < len(routes)-1 {
			try = &attempt{body: body}
			ctx := context.WithValue(r.Context(), attemptKey{}, try)
			if s, ok := route.client.(Silent); ok && (r.Method == http.MethodGet || r.Method == http.MethodHead) && body == nil && r.Header.Get("Upgrade") == "" {
				c, cancel := context.WithCancelCause(ctx)
				defer cancel(nil)
				go try.watch(c, cancel, s)
				ctx = c
			}
			req = r.WithContext(ctx)
		}
		if body != nil {
			if req == r {
				req = r.WithContext(r.Context())
			}
			req.Body = body
		}
		func() {
			defer func() { <-route.active }()
			p.serveTunnel(w, req, sub, ip, route)
		}()
		if try == nil || !try.failed {
			return
		}
	}
	rejectRequest(w, r, http.StatusServiceUnavailable, p.siteDomain)
}
