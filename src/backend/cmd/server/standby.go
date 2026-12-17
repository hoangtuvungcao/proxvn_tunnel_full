package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/tunnel"
)

// Standby connections: the key of a NovaWAF service may be used on up to
// linkMaxConns machines at once. One connection is the primary, the others
// wait and take over. Websites share their name in internal/http/pool.go;
// this file does the same for the fixed ports of L4 apps, where the primary
// owns the listening socket. Ordinary ProxVN accounts are not affected.

const (
	linkMaxConns = 4
	// a client pings every 5 s: one that was silent for longer than this is
	// taken for gone when its own key registers again
	linkStale = 12 * time.Second
	// silent this long: a request it has not answered goes to a standby
	linkSilent = 8 * time.Second
)

var errLinkFull = fmt.Errorf("this service already has %d connections; stop one of them first", linkMaxConns)

// Silent implements httpproxy.Silent.
func (session *clientSession) Silent() bool {
	session.mu.Lock()
	defer session.mu.Unlock()
	limit := linkSilent
	if session.via == "ssh" { // heard only when a keepalive is answered
		limit += sshKeepaliveEvery
	}
	return time.Since(session.lastSeen) > limit
}

// Pool implements httpproxy.Pooled.
func (session *clientSession) Pool() (string, int) {
	if session.pool == "" {
		return "", 1
	}
	return session.pool, linkMaxConns
}

func (session *clientSession) live() bool {
	select {
	case <-session.done:
		return false
	default:
		return true
	}
}

// joinsPool: a registration with the key of a session that is still alive
// is a second process on the same machine (both read the same saved key),
// not a reconnect. s.clientsMu is held.
func (s *server) joinsPool(userID string, old *clientSession) bool {
	if s.link == nil || userID == "" || old.pool == "" || old.userID != userID || !old.live() {
		return false
	}
	old.mu.Lock()
	idle := time.Since(old.lastSeen)
	old.mu.Unlock()
	if idle > linkStale {
		return false
	}
	n := 0
	for _, c := range s.clients {
		if c.pool == old.pool && c.live() {
			n++
		}
	}
	return n < linkMaxConns
}

// portMembers lists the live connections of a fixed port: the owner of the
// socket first, then the standbys, longest waiting first.
func (s *server) portMembers(port int, protocol string) []*clientSession {
	s.clientsMu.RLock()
	var out []*clientSession
	for _, c := range s.clients {
		if c.linkPort == port && c.protocol == protocol && c.live() {
			out = append(out, c)
		}
	}
	s.clientsMu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].standby.Load(), out[j].standby.Load()
		if a != b {
			return !a
		}
		return out[i].connectedAt.Before(out[j].connectedAt)
	})
	return out
}

// joinFixedPort gives a session its app's port: the socket when nobody has
// it, a place in the queue otherwise. s.registrationMu is held.
func (s *server) joinFixedPort(session *clientSession) (int, error) {
	members := s.portMembers(session.linkPort, session.protocol)
	if len(members) >= linkMaxConns {
		return 0, errLinkFull
	}
	if len(members) > 0 && !members[0].standby.Load() {
		session.standby.Store(true)
		return session.linkPort, nil
	}
	if err := s.bindFixedPort(session); err != nil {
		return 0, errors.New("the fixed public port of this application is busy, retry in a minute")
	}
	return session.linkPort, nil
}

func (s *server) bindFixedPort(session *clientSession) (err error) {
	for i := 0; i < 6; i++ { // the socket of the one before may be closing right now
		if i > 0 {
			time.Sleep(20 * time.Millisecond)
		}
		if err = s.ports.claim(session.linkPort, session.key, session.bindPublic); err == nil {
			return nil
		}
	}
	return err
}

// claim binds one exact port, whoever held it before.
func (p *portPool) claim(port int, key string, bind func(int) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.isExcluded(port) {
		return errors.New("port is excluded")
	}
	if err := bind(port); err != nil {
		return err
	}
	delete(p.busyUntil, port)
	p.owners[port] = key
	return nil
}

func (session *clientSession) bindPublic(port int) error {
	var ln net.Listener
	var pc *net.UDPConn
	var err error
	if session.protocol == "udp" {
		pc, err = bindUDP(port)
	} else {
		ln, err = bindTCP(port)
	}
	if err != nil {
		return err
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if !session.live() { // closed meanwhile: Close has run or waits for the lock
		if ln != nil {
			_ = ln.Close()
		}
		if pc != nil {
			_ = pc.Close()
		}
		return net.ErrClosed
	}
	session.publicListener, session.publicUDPConn = ln, pc
	return nil
}

// promoteStandby hands a fixed port to the next connection once its owner
// is gone.
func (s *server) promoteStandby(port int, protocol string) {
	s.registrationMu.Lock()
	defer s.registrationMu.Unlock()
	if s.shutdown.Load() {
		return
	}
	members := s.portMembers(port, protocol)
	if len(members) == 0 || !members[0].standby.Load() {
		return
	}
	for _, c := range members {
		if err := s.bindFixedPort(c); err != nil {
			log.Printf("[link] %s cannot take over port %d: %v", c.clientID, port, err)
			continue
		}
		c.standby.Store(false)
		if !c.live() { // left while it got the socket: its clean-up saw a standby
			continue
		}
		if protocol == "udp" {
			go s.startPublicUDPListener(c)
		} else {
			go s.startPublicListener(c)
		}
		log.Printf("[link] client %s took over %s port %d", c.clientID, protocol, port)
		return
	}
	if _, waiting := s.promoting.LoadOrStore(port, true); !waiting { // one retry at a time
		time.AfterFunc(2*time.Second, func() {
			s.promoting.Delete(port)
			s.promoteStandby(port, protocol)
		})
	}
}

// servePublicPool connects a visitor of a fixed TCP port to the first
// machine that opens a stream.
func (s *server) servePublicPool(owner *clientSession, publicConn net.Conn) {
	host, portStr, _ := net.SplitHostPort(publicConn.RemoteAddr().String())
	port, _ := strconv.ParseUint(portStr, 10, 32)
	members := s.portMembers(owner.linkPort, owner.protocol)
	for i, c := range members { // the first usable one to the front
		if c.suspect.Usable() {
			copy(members[1:i+1], members[:i])
			members[0] = c
			break
		}
	}
	for i, c := range members {
		if c.options != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			opts, err := c.options(ctx)
			cancel()
			if err != nil || !opts.AllowsIP(host) {
				return
			}
		}
		wait := 15 * time.Second
		if i < len(members)-1 {
			wait = 3 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		stream, err := c.openData(ctx, host, uint32(port)) // #nosec G115 -- a port number
		cancel()
		if err != nil {
			c.suspect.Raise()
			s.logOnce(fmt.Sprintf("[link] %s: cannot open stream: %v", c.clientID, err), "link_stream_"+c.clientID, 15*time.Second)
			continue
		}
		c.suspect.Clear()
		if oc, ok := publicConn.(*ownedConn); ok && oc.owner != c {
			// it belongs to the machine that serves it, not to the port's owner
			moved := c.ownStream(oc.Conn)
			if moved == nil {
				_ = stream.Close()
				continue
			}
			oc.owner.mu.Lock()
			delete(oc.owner.streams, oc)
			oc.owner.mu.Unlock()
			publicConn = moved
		}
		if c.observe != nil {
			c.observe(httpproxy.RequestLog{Time: time.Now(), Method: "TCP", URI: "connected", ClientIP: host})
		}
		s.handleProxyStream(c, publicConn, stream)
		return
	}
}

// openData asks the client for a raw connection to its local service.
func (session *clientSession) openData(ctx context.Context, originIP string, originPort uint32) (net.Conn, error) {
	if session.openStream != nil {
		return session.openStream(ctx, originIP, originPort)
	}
	s := session.server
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
		return c, nil
	case <-timer.C:
		return nil, errors.New("timeout waiting for tunnel stream")
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-session.done:
		return nil, errors.New("client disconnected")
	}
}

// linkSessions lists the connections of a service, the primary first.
func (s *server) linkSessions(r linkResource) []*clientSession {
	if r.Kind == "l4" {
		return s.portMembers(r.Port, r.Protocol)
	}
	var out []*clientSession
	if s.httpProxy != nil {
		for _, c := range s.httpProxy.Sessions(r.Subdomain) {
			if cs, ok := c.(*clientSession); ok {
				out = append(out, cs)
			}
		}
	}
	return out
}

func linkConnections(list []*clientSession) []gin.H {
	out := make([]gin.H, 0, len(list))
	for i, c := range list {
		out = append(out, gin.H{"id": c.clientID, "ip": c.remoteIP, "since": c.connectedAt.Unix(), "primary": i == 0,
			"ssh": c.via == "ssh", "version": c.clientVersion, "active": atomic.LoadInt64(&c.activeConnections)})
	}
	return out
}
