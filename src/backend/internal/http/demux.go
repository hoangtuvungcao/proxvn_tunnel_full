package http

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// The HTTPS port can carry three protocols, told apart by the first bytes
// the client sends (every one of them speaks first):
//
//   - "SSH-"          → the SSH gateway (ssh -p 443 ... works through
//     firewalls that only allow web traffic),
//   - TLS ClientHello whose SNI names a passthrough tunnel → the raw TLS
//     stream goes to the owner's machine untouched (end-to-end TLS),
//   - anything else   → the normal HTTPS front door.
//
// Classification runs in its own goroutine per connection with a short read
// deadline, so a silent client cannot stall Accept for everybody else.

// TLSPassthrough is implemented by sessions whose public TLS traffic must be
// relayed without termination (SSH gateway "tls@" mode).
type TLSPassthrough interface {
	TLSPassthrough() bool
}

const (
	demuxSniffTimeout = 10 * time.Second
	// TLS clients send their ClientHello immediately. A client that stays
	// silent this long is waiting for a server greeting, which is SSH
	// (ssh-keyscan and several SSH libraries do this), as sslh assumes.
	demuxSilentIsSSH = 1500 * time.Millisecond
	maxClientHello   = 16*1024 + 5
)

type demuxListener struct {
	inner net.Listener
	p     *HTTPProxyServer
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
	err   error
}

func newDemuxListener(inner net.Listener, p *HTTPProxyServer) *demuxListener {
	d := &demuxListener{inner: inner, p: p, conns: make(chan net.Conn), done: make(chan struct{})}
	go d.loop()
	return d
}

func (d *demuxListener) loop() {
	for {
		c, err := d.inner.Accept()
		if err != nil {
			d.once.Do(func() { d.err = err; close(d.done) })
			return
		}
		go d.classify(c)
	}
}

func (d *demuxListener) Accept() (net.Conn, error) {
	select {
	case c := <-d.conns:
		return c, nil
	case <-d.done:
		return nil, d.err
	}
}

func (d *demuxListener) Close() error {
	err := d.inner.Close()
	d.once.Do(func() { d.err = net.ErrClosed; close(d.done) })
	return err
}

func (d *demuxListener) Addr() net.Addr { return d.inner.Addr() }

// peekedConn replays bytes consumed while classifying.
type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func (d *demuxListener) classify(c net.Conn) {
	br := bufio.NewReaderSize(c, maxClientHello)
	pc := &peekedConn{Conn: c, r: br}
	silent := demuxSniffTimeout
	if d.p.SSHHandoff != nil {
		silent = demuxSilentIsSSH
	}
	_ = c.SetReadDeadline(time.Now().Add(silent))
	if _, err := br.Peek(1); err != nil {
		var ne net.Error
		if d.p.SSHHandoff != nil && errors.As(err, &ne) && ne.Timeout() && br.Buffered() == 0 {
			_ = c.SetReadDeadline(time.Time{})
			d.p.SSHHandoff(pc)
			return
		}
		_ = c.Close()
		return
	}
	_ = c.SetReadDeadline(time.Now().Add(demuxSniffTimeout))
	head, err := br.Peek(4)
	if err != nil {
		_ = c.Close()
		return
	}
	if string(head) == "SSH-" {
		if d.p.SSHHandoff == nil {
			_ = c.Close()
			return
		}
		_ = c.SetReadDeadline(time.Time{})
		d.p.SSHHandoff(pc)
		return
	}
	if head[0] == 0x16 && (d.p.passthroughPossible() || d.p.ExternalTLS != nil) {
		if sni := peekSNI(br); sni != "" {
			if client := d.p.passthroughClient(sni); client != nil {
				_ = c.SetReadDeadline(time.Time{})
				d.p.relayTLS(pc, client)
				return
			}
			if d.p.ExternalTLS != nil && !d.p.ownsName(sni) {
				_ = c.SetReadDeadline(time.Time{})
				if d.p.ExternalTLS(pc, sni) {
					return
				}
			}
		}
	}
	_ = c.SetReadDeadline(time.Time{})
	select {
	case d.conns <- pc:
	case <-d.done:
		_ = c.Close()
	}
}

var errStopHandshake = errors.New("sni captured")

// peekSNI reads the ServerName from a buffered ClientHello without consuming it.
func peekSNI(br *bufio.Reader) string {
	hdr, err := br.Peek(5)
	if err != nil {
		return ""
	}
	n := 5 + (int(hdr[3])<<8 | int(hdr[4])) // record header + record length
	if n > maxClientHello {
		return ""
	}
	data, err := br.Peek(n)
	if err != nil {
		return ""
	}
	var sni string
	_ = tls.Server(&replayConn{r: bytes.NewReader(data)}, &tls.Config{
		GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) {
			sni = h.ServerName
			return nil, errStopHandshake
		},
	}).Handshake()
	return strings.ToLower(sni)
}

// replayConn feeds recorded bytes to crypto/tls and discards its output.
type replayConn struct{ r io.Reader }

func (c *replayConn) Read(p []byte) (int, error)       { return c.r.Read(p) }
func (c *replayConn) Write(p []byte) (int, error)      { return 0, io.ErrClosedPipe }
func (c *replayConn) Close() error                     { return nil }
func (c *replayConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *replayConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *replayConn) SetDeadline(time.Time) error      { return nil }
func (c *replayConn) SetReadDeadline(time.Time) error  { return nil }
func (c *replayConn) SetWriteDeadline(time.Time) error { return nil }

func (p *HTTPProxyServer) passthroughPossible() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.passthroughCount > 0
}

// passthroughClient returns the TLS-passthrough tunnel for an SNI name.
func (p *HTTPProxyServer) passthroughClient(sni string) ClientSession {
	sub := p.extractSubdomain(stripPort(sni))
	if sub == "" {
		return nil
	}
	p.mu.RLock()
	route := p.subdomains[sub]
	p.mu.RUnlock()
	if route == nil || !route.passthrough || isEdgeOnly(route.client) {
		return nil
	}
	return route.client
}

// relayTLS splices a visitor's raw TLS connection to the tunnel owner.
func (p *HTTPProxyServer) relayTLS(visitor net.Conn, client ClientSession) {
	defer visitor.Close()
	ip := ""
	if host, _, err := net.SplitHostPort(visitor.RemoteAddr().String()); err == nil {
		ip = host
	}
	if p.AllowVisitor != nil && !p.AllowVisitor(ip) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if prov, ok := client.(OptionsProvider); ok {
		opts, err := prov.TunnelOptions(ctx)
		if err != nil || !opts.AllowsIP(ip) {
			return
		}
	}
	upstream, err := client.OpenStream(ctx)
	if err != nil {
		return
	}
	defer upstream.Close()
	if obs, ok := client.(RequestObserver); ok && obs.WantsRequestLog() {
		obs.ObserveRequest(RequestLog{Time: time.Now(), Method: "TLS", URI: "(end-to-end encrypted)", ClientIP: ip, Status: 0})
	}
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(upstream, visitor); closeWrite(upstream); done <- struct{}{} }()
	go func() { _, _ = io.Copy(visitor, upstream); closeWrite(visitor); done <- struct{}{} }()
	select {
	case <-done:
	case <-client.Done():
	}
	// Give the other direction a moment to drain after a half-close.
	select {
	case <-done:
	case <-time.After(30 * time.Second):
	case <-client.Done():
	}
}

func closeWrite(c net.Conn) {
	type cw interface{ CloseWrite() error }
	if w, ok := c.(cw); ok {
		_ = w.CloseWrite()
		return
	}
	switch inner := c.(type) {
	case *peekedConn:
		closeWrite(inner.Conn)
	case *limitedConn:
		closeWrite(inner.Conn)
	}
}
