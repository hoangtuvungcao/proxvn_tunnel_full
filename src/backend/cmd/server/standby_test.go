package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/tunnel"
)

func standbyServer(t *testing.T, protocol string) (*server, int) {
	s := sessionTestServer()
	ln, err := net.Listen("tcp", ":0") // a port nobody uses
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	s.ports = newPortPool(port, port, nil)
	s.link = testLinkServer(linkModeActive).link
	s.link.index(&linkResource{Ref: "z1-a1", Kind: "l4", UserID: "u1", Protocol: protocol, Port: port, State: "active"})
	s.link.index(&linkResource{Ref: "z1", Kind: "origin", UserID: "u2", Subdomain: "o-abcdefghij", State: "active"})
	return s, port
}

// joinL4 registers a machine the way prepareClient does.
func joinL4(t *testing.T, s *server, id, protocol string, open func() (net.Conn, error)) (*clientSession, error) {
	t.Helper()
	c := testClientSession(s, id, id+"-key")
	c.protocol, c.userID, c.lastSeen = protocol, "u1", time.Now()
	c.openStream = func(context.Context, string, uint32) (net.Conn, error) { return open() }
	s.registrationMu.Lock()
	defer s.registrationMu.Unlock()
	sub, port := "", 0
	if err := s.linkPolicy(c, &sub, &port); err != nil {
		t.Fatal(err)
	}
	p, err := s.allocatePublicPort(c, port)
	if err != nil {
		return nil, err
	}
	c.publicPort = p
	s.addClient(c)
	go s.startPublicListener(c)
	t.Cleanup(c.Close)
	return c, nil
}

func says(name string) func() (net.Conn, error) {
	return func() (net.Conn, error) {
		a, b := net.Pipe()
		go func() { _, _ = io.WriteString(b, name); _ = b.Close() }()
		return a, nil
	}
}

func dialPort(port int) string {
	for i := 0; i < 100; i++ {
		c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), time.Second)
		if err == nil {
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			b, _ := io.ReadAll(c)
			_ = c.Close()
			return string(b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return "no answer"
}

func TestFixedPortMovesToTheStandby(t *testing.T) {
	s, port := standbyServer(t, "tcp")
	a, err := joinL4(t, s, "a", "tcp", says("a"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := joinL4(t, s, "b", "tcp", says("b"))
	if err != nil || !b.standby.Load() || a.standby.Load() {
		t.Fatal("the second machine is not a standby", err)
	}
	if got := dialPort(port); got != "a" {
		t.Fatalf("got %q", got)
	}
	s.removeClient(a)
	for i := 0; b.standby.Load() && i < 100; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if got := dialPort(port); got != "b" {
		t.Fatalf("after the primary left: %q", got)
	}
	// and the first one comes back as a standby
	a, err = joinL4(t, s, "a", "tcp", says("a"))
	if err != nil || !a.standby.Load() {
		t.Fatal("returned machine took the port", err)
	}
	for _, id := range []string{"c", "d"} {
		if _, err := joinL4(t, s, id, "tcp", says(id)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := joinL4(t, s, "e", "tcp", says("e")); !errors.Is(err, errLinkFull) {
		t.Fatalf("fifth connection: %v", err)
	}
	res := *s.link.byRef["z1-a1"]
	list := s.linkSessions(res)
	if len(list) != 4 || list[0] != b {
		t.Fatalf("list of connections is wrong: %d", len(list))
	}
}

func TestFixedPortSkipsAMachineWhoseAppIsOff(t *testing.T) {
	s, port := standbyServer(t, "tcp")
	tries := 0
	if _, err := joinL4(t, s, "a", "tcp", func() (net.Conn, error) { tries++; return nil, errors.New("refused") }); err != nil {
		t.Fatal(err)
	}
	if _, err := joinL4(t, s, "b", "tcp", says("b")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if got := dialPort(port); got != "b" {
			t.Fatalf("got %q", got)
		}
	}
	if tries != 1 {
		t.Fatalf("the machine that is off was asked %d times", tries)
	}
}

func TestFixedUDPPortMovesToTheStandby(t *testing.T) {
	s, port := standbyServer(t, "udp")
	a, err := joinL4(t, s, "a", "udp", says("a"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := joinL4(t, s, "b", "udp", says("b"))
	if err != nil || !b.standby.Load() {
		t.Fatal("not a standby", err)
	}
	s.removeClient(a)
	for i := 0; b.standby.Load() && i < 100; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	b.mu.Lock()
	pc := b.publicUDPConn
	b.mu.Unlock()
	if pc == nil || pc.LocalAddr().(*net.UDPAddr).Port != port {
		t.Fatal("the standby does not hold the UDP port")
	}
}

// The app of a dropped connection must be able to come back at once, while
// the server still holds the dead session.
func TestFixedPortReconnect(t *testing.T) {
	s, port := standbyServer(t, "tcp")
	a, err := joinL4(t, s, "a", "tcp", says("old"))
	if err != nil {
		t.Fatal(err)
	}
	a.Close()
	b, err := joinL4(t, s, "b", "tcp", says("new"))
	if err != nil || b.standby.Load() {
		t.Fatal("a dead session still holds the port", err)
	}
	if got := dialPort(port); got != "new" {
		t.Fatalf("got %q", got)
	}
	s.removeClient(a)
	time.Sleep(50 * time.Millisecond)
	if got := dialPort(port); got != "new" {
		t.Fatalf("late clean-up of the old session broke the new one: %q", got)
	}
}

// Two processes on one machine read the same saved key.
func TestSecondProcessJoinsInsteadOfKicking(t *testing.T) {
	s, _ := standbyServer(t, "tcp")
	s.httpProxy = httpproxy.NewHTTPProxyServer(nil, "example.test", "", 443, http.NotFoundHandler(), nil)
	reg := func(gen int64) *clientSession {
		c := testClientSession(s, "", "")
		c.userID, c.lastSeen = "u2", time.Now()
		if _, err := s.prepareClient(c, tunnel.Message{ClientID: "host", Key: "saved-key-123", Generation: gen, Protocol: "http", Target: "localhost:80", Version: tunnel.Version}); err != nil {
			t.Fatal(err)
		}
		return c
	}
	first, second := reg(1), reg(1)
	if !first.live() || second.clientID == first.clientID || second.key == first.key {
		t.Fatal("the second process replaced the first")
	}
	if got := len(s.linkSessions(*s.link.byRef["z1"])); got != 2 {
		t.Fatalf("%d connections", got)
	}
	if first.subdomain != "o-abcdefghij" || second.subdomain != first.subdomain {
		t.Fatal("names differ")
	}
	// the first went silent: now the same key is a reconnect
	first.lastSeen = time.Now().Add(-time.Minute)
	third := reg(2)
	if first.live() || third.clientID != first.clientID {
		t.Fatal("a reconnect did not replace the dead session")
	}
	// leaving keeps no reservation that would lock out other machines
	s.removeClient(second)
	s.removeClient(third)
	if sub, ok, _ := s.reservations.GetReservedSubdomain(second.key); ok {
		t.Fatalf("%s is reserved", sub)
	}
}

// A client whose ping got lost comes back before the server gave its old
// session up: the new one takes its place instead of queueing behind it.
func TestReconnectReplacesItsOwnGhost(t *testing.T) {
	for _, proto := range []string{"http", "udp"} {
		s, _ := standbyServer(t, "udp")
		s.httpProxy = httpproxy.NewHTTPProxyServer(nil, "example.test", "", 443, http.NotFoundHandler(), nil)
		uid := map[string]string{"http": "u2", "udp": "u1"}[proto]
		reg := func(gen int64) *clientSession {
			c := testClientSession(s, "", "")
			c.userID, c.lastSeen = uid, time.Now()
			t.Cleanup(c.Close)
			if _, err := s.prepareClient(c, tunnel.Message{ClientID: "host", Key: "saved-key-123", Generation: gen, Protocol: proto, Target: "localhost:80", Version: tunnel.Version}); err != nil {
				t.Fatal(err)
			}
			return c
		}
		old := reg(1)
		old.lastSeen = time.Now().Add(-10500 * time.Millisecond)
		fresh := reg(2)
		t.Logf("%s: old live=%v, new standby=%v", proto, old.live(), fresh.standby.Load())
		if old.live() {
			t.Errorf("%s: the dead session stays primary after its own client reconnected", proto)
		}
	}
}

// A visitor whom a standby serves is not cut when the main machine leaves.
func TestStandbyKeepsItsVisitors(t *testing.T) {
	s, port := standbyServer(t, "tcp")
	a, err := joinL4(t, s, "a", "tcp", func() (net.Conn, error) { return nil, io.EOF })
	if err != nil {
		t.Fatal(err)
	}
	if _, err = joinL4(t, s, "b", "tcp", func() (net.Conn, error) {
		x, y := net.Pipe()
		go func() { _, _ = io.Copy(y, y) }()
		return x, nil
	}); err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 2)
	_, _ = c.Write([]byte("hi"))
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatal(err)
	}
	s.removeClient(a)
	time.Sleep(200 * time.Millisecond)
	_, _ = c.Write([]byte("hi"))
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Error("connection served by the standby was cut:", err)
	}
}

func TestFullMachineHandsTCPOver(t *testing.T) {
	s, port := standbyServer(t, "tcp")
	a, err := joinL4(t, s, "a", "tcp", says("a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = joinL4(t, s, "b", "tcp", says("b")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 256; i++ {
		x, y := net.Pipe()
		defer y.Close()
		if a.ownStream(x) == nil {
			t.Fatal("full early")
		}
	}
	if got := dialPort(port); got != "b" {
		t.Errorf("primary full, standby idle, visitor got %q", got)
	}
}

// An SSH machine is heard every 20 s only.
func TestSilenceOfAnSSHMachine(t *testing.T) {
	for via, want := range map[string]bool{"": true, "ssh": false} {
		c := &clientSession{via: via, lastSeen: time.Now().Add(-15 * time.Second)}
		if c.Silent() != want {
			t.Errorf("via %q silent=%v", via, !want)
		}
	}
}
