package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"proxvn/backend/internal/config"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/tunnel"
)

// ---- httpproxy.ClientSession implementation --------------------------------

func (session *clientSession) GetID() string  { return session.clientID }
func (session *clientSession) GetKey() string { return session.key }
func (session *clientSession) LocalTarget() string {
	if session.via == "ssh" {
		// The real target lives only in the user's ssh -R argument; speak
		// plain HTTP with a Host header dev servers accept.
		return "localhost:80"
	}
	return session.target
}
func (session *clientSession) Done() <-chan struct{} { return session.done }

// TunnelOptions implements httpproxy.OptionsProvider (nil = defaults).
func (session *clientSession) TunnelOptions(ctx context.Context) (*httpproxy.TunnelOptions, error) {
	if session.options == nil {
		return nil, nil
	}
	return session.options(ctx)
}

// WantsRequestLog and ObserveRequest implement httpproxy.RequestObserver.
func (session *clientSession) WantsRequestLog() bool { return session.observe != nil }
func (session *clientSession) ObserveRequest(l httpproxy.RequestLog) {
	if session.observe != nil {
		session.observe(l)
	}
}

// TLSPassthrough implements httpproxy.TLSPassthrough.
func (session *clientSession) TLSPassthrough() bool { return session.passthrough }

// OpenStream asks the client to open a raw data connection to its local
// service and returns it once the client dials back. Traffic is counted
// towards the session and server totals.
func (session *clientSession) OpenStream(ctx context.Context) (net.Conn, error) {
	s := session.server
	if session.openStream != nil {
		c, err := session.openStream(ctx, "127.0.0.1", 0)
		if err != nil {
			return nil, err
		}
		atomic.AddInt64(&session.activeConnections, 1)
		atomic.AddUint64(&session.totalConnections, 1)
		atomic.AddUint64(&s.totalConnections, 1)
		return &countingConn{Conn: c, session: session}, nil
	}
	proxyID, err := tunnel.GenerateID()
	if err != nil {
		return nil, err
	}
	waitCh, err := s.registerProxyWaiter(session, proxyID)
	if err != nil {
		return nil, err
	}
	defer s.removeProxyWaiter(proxyID, waitCh)

	if err := session.enc.Encode(tunnel.Message{Type: "proxy", Key: session.key, ClientID: session.clientID, ID: proxyID}); err != nil {
		return nil, err
	}

	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case c := <-waitCh:
		if c == nil {
			return nil, errors.New("client could not reach local service")
		}
		atomic.AddInt64(&session.activeConnections, 1)
		atomic.AddUint64(&session.totalConnections, 1)
		atomic.AddUint64(&s.totalConnections, 1)
		return &countingConn{Conn: c, session: session}, nil
	case <-timer.C:
		return nil, errors.New("timeout waiting for tunnel stream")
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-session.done:
		return nil, errors.New("client disconnected")
	}
}

// countingConn counts bytes of an HTTP stream.
// Read = response from the user's app (downstream to visitor) → bytesUp
// (same orientation as TCP tunnels: client→server is "up").
type countingConn struct {
	net.Conn
	session *clientSession
	closed  atomic.Bool
}

func (c *countingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		atomic.AddUint64(&c.session.bytesUp, uint64(n))
		atomic.AddUint64(&c.session.server.totalBytesUp, uint64(n))
	}
	return n, err
}

func (c *countingConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		atomic.AddUint64(&c.session.bytesDown, uint64(n))
		atomic.AddUint64(&c.session.server.totalBytesDown, uint64(n))
	}
	return n, err
}

func (c *countingConn) Close() error {
	if c.closed.CompareAndSwap(false, true) {
		atomic.AddInt64(&c.session.activeConnections, -1)
	}
	return c.Conn.Close()
}

// ---- HTTPS front door ------------------------------------------------------

// initHTTPProxy starts the HTTPS proxy (tunnels + site) when HTTP_DOMAIN is set.
func (s *server) initHTTPProxy(cfg *config.Config, site http.Handler) {
	httpDomain := strings.Trim(strings.ToLower(cfg.Server.HTTPDomain), ". ")
	if httpDomain == "" {
		log.Printf("[http] HTTP_DOMAIN not configured - HTTP tunneling disabled (TCP/UDP still work)")
		return
	}
	siteDomain := strings.Trim(strings.ToLower(cfg.Server.SiteDomain), ". ")
	if siteDomain == "" {
		siteDomain = httpDomain
	}

	cm := httpproxy.NewCertManager()
	if err := cm.LoadCertificate(); err != nil {
		if !cfg.Server.AutoSelfSignedHTTPS {
			log.Printf("[http] %v - HTTP tunneling disabled (need wildcard cert for *.%s)", err, httpDomain)
			return
		}
		names := []string{httpDomain}
		if siteDomain != httpDomain {
			names = append(names, siteDomain)
		}
		if err := cm.GenerateSelfSignedWildcard(cfg.Server.DataDir, names...); err != nil {
			log.Printf("[http] cannot create self-signed certificate: %v", err)
			return
		}
	}
	certFile, keyFile, _ := cm.GetCertFiles()
	certs, err := httpproxy.NewCertReloader(certFile, keyFile)
	if err != nil {
		log.Printf("[http] certificate error: %v", err)
		return
	}

	var extra []string
	for _, r := range strings.Split(cfg.Server.ReservedSubdomains, ",") {
		if r = strings.TrimSpace(r); r != "" {
			extra = append(extra, r)
		}
	}
	p := httpproxy.NewHTTPProxyServer(certs, httpDomain, siteDomain, cfg.Server.HTTPPort, site, extra)
	p.RealIP = httpproxy.ClientIP
	p.AllowVisitor = s.allowVisitor
	if cfg.SSH.Port > 0 || cfg.SSH.OnHTTPSPort {
		// Protocol detection on :443 serves tls@ passthrough tunnels and,
		// with SSH_ON_HTTPS, "ssh -p 443".
		p.Demux = true
		if cfg.SSH.OnHTTPSPort {
			p.SSHHandoff = s.handoffSSH
		}
	}
	s.httpProxy = p

	log.Printf("[http] %s (expires %s)", cm.GetCertificateInfo(), certs.NotAfter().Format("2006-01-02"))

	go func() {
		if err := p.StartReady(func() {
			if s.updateReadiness != nil {
				s.updateReadiness.https.Store(true)
			}
		}); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[http] HTTPS proxy on port %d failed: %v (port in use?)", cfg.Server.HTTPPort, err)
		}
	}()

	if addr := strings.TrimSpace(cfg.Server.HTTPPlainAddr); addr != "" && addr != "off" && addr != "0" {
		go func() {
			if err := p.StartPlainHTTPReady(addr, func() {
				if s.updateReadiness != nil {
					s.updateReadiness.plainHTTP.Store(true)
				}
			}); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("[http] plain HTTP %s not started: %v", addr, err)
			}
		}()
	}
}

// registerHTTPClient assigns a subdomain: the requested one if free (or
// reserved for this key), else this key's previous one, else random.
func (s *server) registerHTTPClient(session *clientSession, requested string) error {
	if s.httpProxy == nil {
		return errors.New("HTTP tunnels are not enabled on this server (HTTP_DOMAIN not set)")
	}

	// ownedByOther: permanently claimed by another registered user.
	ownedByOther := func(sub string) bool {
		if s.db == nil {
			return false
		}
		owner, err := s.db.GetSubdomainOwner(sub)
		return err != nil || (owner != "" && owner != session.userID)
	}

	candidates := make([]string, 0, 3)
	if requested != "" && httpproxy.ValidateSubdomain(requested) && len(requested) >= 3 && len(requested) <= 32 && !s.httpProxy.IsReserved(requested) && !ownedByOther(requested) {
		if other, err := s.reservations.IsSubdomainReservedByOther(requested, session.key); err == nil && !other {
			candidates = append(candidates, requested)
		}
	}
	if sub, ok, err := s.reservations.GetReservedSubdomain(session.key); err == nil && ok && sub != "" {
		candidates = append(candidates, sub)
	}

	for _, sub := range candidates {
		if !httpproxy.ValidateSubdomain(sub) || s.httpProxy.IsReserved(sub) || ownedByOther(sub) {
			continue
		}
		if other, err := s.reservations.IsSubdomainReservedByOther(sub, session.key); err != nil || other {
			continue
		}
		if err := s.httpProxy.RegisterClient(sub, session); err == nil {
			session.subdomain = sub
			if s.db != nil && session.userID != "" {
				s.db.TouchSubdomainClaim(sub)
			}
			return nil
		}
	}
	for i := 0; i < 10; i++ {
		sub, err := httpproxy.GenerateSubdomain()
		if err != nil {
			return err
		}
		if other, err := s.reservations.IsSubdomainReservedByOther(sub, session.key); err != nil || other || ownedByOther(sub) {
			continue
		}
		if err := s.httpProxy.RegisterClient(sub, session); err == nil {
			session.subdomain = sub
			return nil
		}
	}
	return errors.New("could not allocate subdomain")
}

// unregisterHTTPClient removes a client from HTTP tunneling.
func (s *server) unregisterHTTPClient(session *clientSession) {
	if s.httpProxy != nil && session.subdomain != "" {
		s.httpProxy.UnregisterClient(session.subdomain, session)
	}
}

// handleHTTPResponse handles legacy JSON responses (old protocol); harmless no-op
// unless a request is waiting.
func (s *server) handleHTTPResponse(msg tunnel.Message) {
	s.httpReqMu.Lock()
	respCh, exists := s.httpRequests[msg.ID]
	if exists {
		delete(s.httpRequests, msg.ID)
	}
	s.httpReqMu.Unlock()
	if !exists {
		return
	}
	select {
	case respCh <- &httpproxy.HTTPResponse{StatusCode: msg.StatusCode, Headers: msg.Headers, Body: msg.Body}:
	default:
	}
}
