package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/mailer"
	"proxvn/backend/internal/models"
	"proxvn/backend/internal/tunnel"
)

func sessionTestServer() *server {
	return &server{
		clients: make(map[string]*clientSession), reservations: NewMemoryReservationStore(),
		udpSessions: make(map[string]*udpServerSession), udpClientAddrs: make(map[string]*net.UDPAddr),
		proxyWaiting: make(map[string]chan net.Conn), throttledLogs: make(map[string]time.Time),
	}
}

func testClientSession(s *server, id, key string) *clientSession {
	return &clientSession{server: s, clientID: id, key: key, state: tunnel.NewStateMachine(),
		done: make(chan struct{}), remoteIP: "198.51.100.10", connectedAt: time.Now()}
}

func TestStaleReconnectPreservesActiveSession(t *testing.T) {
	s := sessionTestServer()
	active := testClientSession(s, "same-client", "existing-reconnect-key")
	active.generation = 3
	s.clients[active.clientID] = active
	rejected := testClientSession(s, "", "")
	_, err := s.prepareClient(rejected, tunnel.Message{ClientID: active.clientID, Key: active.key, Generation: 2, Protocol: "tcp", Version: tunnel.Version})
	if err == nil {
		t.Fatal("stale generation accepted")
	}
	s.removeClient(rejected)
	if got := s.getClient(active.clientID); got != active {
		t.Fatal("rejecting stale reconnect replaced or removed the active session")
	}
	select {
	case <-active.done:
		t.Fatal("stale reconnect closed the active session")
	default:
	}
}

func TestConcurrentRegistrationEnforcesLimitBeforePublication(t *testing.T) {
	s := sessionTestServer()
	s.maxTunnelsPerIP = 1
	s.ports = newPortPool(41000, 41200, nil)
	const count = 16
	start := make(chan struct{})
	var wg sync.WaitGroup
	var successes int
	var mu sync.Mutex
	stopReader := make(chan struct{})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			select {
			case <-stopReader:
				return
			default:
			}
			s.clientsMu.RLock()
			for _, c := range s.clients {
				if c.key == "" || c.publicPort == 0 || len(c.udpSecret) != 32 || len(c.udpKey) != 64 {
					t.Error("partially initialized registration published")
				}
			}
			s.clientsMu.RUnlock()
		}
	}()
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			c := testClientSession(s, "", "")
			_, err := s.prepareClient(c, tunnel.Message{ClientID: "shared-hostname", Protocol: "tcp", Generation: 1, Version: tunnel.Version})
			if err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			} else {
				c.Close()
			}
		}()
	}
	close(start)
	wg.Wait()
	close(stopReader)
	<-readerDone
	defer func() {
		for _, c := range s.clients {
			c.Close()
		}
	}()
	if successes != 1 || len(s.clients) != 1 {
		t.Fatalf("want exactly one live registration, got %d successes and %d clients", successes, len(s.clients))
	}
}

func TestProxyCallbacksRequireOwnerAndCleanUpBufferedConnections(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "owner-key")
	attacker := testClientSession(s, "other", "other-key")
	wait, err := s.registerProxyWaiter(owner, "request-id")
	if err != nil {
		t.Fatal(err)
	}
	bad, badPeer := net.Pipe()
	defer badPeer.Close()
	s.dispatchProxyConnection(bad, "request-id", attacker.key)
	_ = badPeer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := badPeer.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("unauthenticated connection not closed: %v", err)
	}
	s.cancelProxyConnection(attacker, "request-id")
	select {
	case <-wait:
		t.Fatal("another client's proxy_error cancelled the owner request")
	default:
	}
	good, goodPeer := net.Pipe()
	defer goodPeer.Close()
	s.dispatchProxyConnection(good, "request-id", owner.key)
	// Simulate a request timeout at the exact moment dispatch buffered a stream.
	s.removeProxyWaiter("request-id", wait)
	_ = goodPeer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := goodPeer.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("connection racing waiter timeout leaked: %v", err)
	}
}

func TestRawProxyPreservesPayloadBufferedWithHandshake(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "owner-key")
	wait, err := s.registerProxyWaiter(owner, "request-id")
	if err != nil {
		t.Fatal(err)
	}
	defer s.removeProxyWaiter("request-id", wait)
	serverConn, peer := net.Pipe()
	defer peer.Close()
	go s.handleConnection(serverConn)
	header, _ := json.Marshal(tunnel.Message{Type: "proxy", ID: "request-id", Key: owner.key})
	payload := []byte("GET /health HTTP/1.1\r\nHost: service\r\n\r\n")
	writeDone := make(chan error, 1)
	go func() {
		_, err := peer.Write(append(append(header, '\n'), payload...))
		writeDone <- err
	}()
	var stream net.Conn
	select {
	case stream = <-wait:
	case <-time.After(time.Second):
		t.Fatal("proxy stream not dispatched")
	}
	defer stream.Close()
	_ = stream.SetReadDeadline(time.Now().Add(time.Second))
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(stream, got); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("first proxy bytes corrupted: got %q, err %v", got, err)
	}
	if err := <-writeDone; err != nil {
		t.Fatal(err)
	}
}

func TestUDPAuthenticationOwnershipAndReplay(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "private-reconnect-key")
	owner.udpSecret = bytes.Repeat([]byte{1}, 32)
	owner.udpKey = tunnel.UDPRoutingKey(owner.udpSecret)
	other := testClientSession(s, "other", "other-key")
	s.addClient(owner)
	flow := &udpServerSession{id: "flow", owner: owner, clientKey: owner.udpKey, closed: make(chan struct{})}
	s.udpSessions[flow.id] = flow
	first := &net.UDPAddr{IP: net.ParseIP("198.51.100.10"), Port: 1000}
	spoofed := &net.UDPAddr{IP: net.ParseIP("203.0.113.10"), Port: 2000}
	// Unknown and plaintext handshake packets never allocate return addresses.
	s.handleUDPControlPacket(buildUDPMessage(udpMsgHandshake, "unknown", "", nil), spoofed)
	s.handleUDPControlPacket(buildUDPMessage(udpMsgHandshake, owner.udpKey, "", nil), spoofed)
	if len(s.udpClientAddrs) != 0 {
		t.Fatal("unauthenticated UDP packet registered a return address")
	}
	proof, err := tunnel.EncryptUDPPacket(owner.udpSecret, udpMsgHandshake, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	packet := buildUDPMessage(udpMsgHandshake, owner.udpKey, "", proof)
	s.handleUDPControlPacket(packet, first)
	s.handleUDPControlPacket(packet, spoofed)
	if got := s.udpClientAddrs[owner.udpKey]; got == nil || got.String() != first.String() {
		t.Fatal("replayed handshake moved the authenticated return address")
	}
	s.closeOwnedUDPSession(other, flow.id)
	if s.udpSessions[flow.id] != flow {
		t.Fatal("different client closed another client's UDP flow")
	}
	s.closeOwnedUDPSession(owner, flow.id)
	select {
	case <-flow.closed:
	default:
		t.Fatal("owner could not close its UDP flow")
	}
}

func TestOldUDPReaderCannotCloseReusedSessionID(t *testing.T) {
	s := sessionTestServer()
	old := &udpServerSession{id: "reused", closed: make(chan struct{})}
	current := &udpServerSession{id: "reused", closed: make(chan struct{})}
	s.udpSessions[current.id] = current
	s.closeUDPInstance(old)
	if s.udpSessions[current.id] != current {
		t.Fatal("old reader cleanup removed a replacement session")
	}
	select {
	case <-current.closed:
		t.Fatal("old reader closed a replacement session")
	default:
	}
}

func TestUDPServerRepliesAreAuthenticatedAndCannotBeReflected(t *testing.T) {
	serverUDP, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer serverUDP.Close()
	peer, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	s := sessionTestServer()
	s.udpServer = serverUDP
	owner := testClientSession(s, "owner", "private-reconnect-key-never-put-on-udp")
	owner.udpSecret = bytes.Repeat([]byte{2}, 32)
	owner.udpKey = tunnel.UDPRoutingKey(owner.udpSecret)
	s.addClient(owner)
	defer owner.Close()
	for _, test := range []struct {
		request  byte
		response byte
		payload  []byte
	}{
		{udpMsgHandshake, udpMsgHandshake, nil},
		{udpMsgPing, udpMsgPong, []byte("timestamp")},
	} {
		proof, err := tunnel.EncryptUDPPacket(owner.udpSecret, test.request, "", test.payload)
		if err != nil {
			t.Fatal(err)
		}
		s.handleUDPControlPacket(buildUDPMessage(test.request, owner.udpKey, "", proof), peer.LocalAddr().(*net.UDPAddr))
		_ = peer.SetReadDeadline(time.Now().Add(time.Second))
		buffer := make([]byte, 2048)
		n, _, err := peer.ReadFromUDP(buffer)
		if err != nil {
			t.Fatal(err)
		}
		packet := buffer[:n]
		if packet[0] != test.response || bytes.Contains(packet, []byte(owner.key)) {
			t.Fatal("wrong response type or private reconnect credential exposed on UDP")
		}
		key, idx, ok := decodeUDPField(packet, 1)
		if !ok || key != owner.udpKey {
			t.Fatal("wrong UDP routing token")
		}
		if test.response != udpMsgHandshake {
			_, idx, ok = decodeUDPField(packet, idx)
			if !ok {
				t.Fatal("malformed response session ID")
			}
		}
		got, err := tunnel.DecryptUDPPacket(owner.udpSecret, test.response|0x80, "", packet[idx:])
		if err != nil || !bytes.Equal(got, test.payload) {
			t.Fatalf("response authentication/payload mismatch: got %q err %v", got, err)
		}
		spoofed := &net.UDPAddr{IP: net.ParseIP("203.0.113.10"), Port: 2000}
		s.handleUDPControlPacket(packet, spoofed)
		if got := s.udpClientAddrs[owner.udpKey]; got.String() != peer.LocalAddr().String() {
			t.Fatal("reflected server packet replaced the client address")
		}
	}
}

func TestSessionCloseClosesEstablishedDataStreams(t *testing.T) {
	s := sessionTestServer()
	owner := testClientSession(s, "owner", "owner-key")
	conn, peer := net.Pipe()
	defer peer.Close()
	owned := owner.ownStream(conn)
	if owned == nil {
		t.Fatal("could not associate data stream with its owner")
	}
	owner.Close()
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("data stream survived owner disconnect: %v", err)
	}
	late, latePeer := net.Pipe()
	defer late.Close()
	defer latePeer.Close()
	if owner.ownStream(late) != nil {
		t.Fatal("closed owner accepted a new data stream")
	}
	if err := owned.Close(); err != nil {
		t.Fatalf("closing owned stream twice failed: %v", err)
	}
}

func TestTunnelAPIKeyRespectsEmailVerificationPolicy(t *testing.T) {
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "verification.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	previous := siteStore
	siteStore = &siteSettingsStore{cur: siteSettings{RequireEmailVerification: true}}
	defer func() { siteStore = previous }()
	s := sessionTestServer()
	s.db = db
	s.ports = newPortPool(41201, 41400, nil)
	s.mail = &accountMail{m: mailer.New(mailer.Config{
		Enabled: true, Host: "smtp.example.test", User: "sender@example.test", Password: "test-only-password",
	})}
	for _, test := range []struct {
		name     string
		verified bool
		role     string
		allow    bool
	}{
		{"unverified", false, models.UserRoleUser, false},
		{"verified", true, models.UserRoleUser, true},
		{"admin", false, models.UserRoleAdmin, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			u := &models.User{Username: test.name, Email: test.name + "@example.test", Password: "test-hash",
				APIKey: "test-api-key-" + test.name, EmailVerified: test.verified, Role: test.role}
			if err := db.CreateUser(u); err != nil {
				t.Fatal(err)
			}
			c := testClientSession(s, "", "")
			defer s.removeClient(c)
			_, err := s.prepareClient(c, tunnel.Message{ClientID: test.name, Token: u.APIKey, Protocol: "tcp", Generation: 1, Version: tunnel.Version})
			if test.allow && err != nil {
				t.Fatalf("eligible account rejected: %v", err)
			}
			if !test.allow && (err == nil || !strings.Contains(err.Error(), "not verified")) {
				t.Fatalf("unverified account allowed or wrong rejection: %v", err)
			}
		})
	}
}

func TestShutdownClosesListenersAndPreservesReservations(t *testing.T) {
	s := sessionTestServer()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	s.listener, s.udpServer = listener, udp
	c := testClientSession(s, "shutdown-client", "shutdown-key")
	c.publicPort = 42001
	c.udpSecret = bytes.Repeat([]byte{3}, 32)
	c.udpKey = tunnel.UDPRoutingKey(c.udpSecret)
	s.addClient(c)
	s.Shutdown(nil)
	if !s.shutdown.Load() {
		t.Fatal("shutdown flag not set")
	}
	if _, err := listener.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("TCP listener still open: %v", err)
	}
	if _, _, err := udp.ReadFromUDP(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("UDP listener still open: %v", err)
	}
	port, ok, err := s.reservations.GetReservedPort(c.key)
	if err != nil || !ok || port != c.publicPort {
		t.Fatalf("shutdown lost the reconnect reservation: port=%d ok=%t err=%v", port, ok, err)
	}
	select {
	case <-c.done:
	default:
		t.Fatal("shutdown left a client active")
	}
	s.Shutdown(nil) // repeated shutdown must return safely
}

type failingOwnershipStore struct{ ReservationStore }

func (f failingOwnershipStore) IsPortReservedByOther(int, string) (bool, error) {
	return false, errors.New("reservation store unavailable")
}

func (f failingOwnershipStore) IsSubdomainReservedByOther(string, string) (bool, error) {
	return false, errors.New("reservation store unavailable")
}

func TestAddressOwnershipChecksFailClosed(t *testing.T) {
	s := sessionTestServer()
	s.reservations = failingOwnershipStore{s.reservations}
	s.ports = newPortPool(45400, 45400, nil)
	c := testClientSession(s, "ownership-check", "ownership-key")
	c.protocol = "tcp"
	if _, err := s.allocatePublicPort(c, 45400); err == nil || c.publicListener != nil {
		t.Fatal("port allocated while ownership could not be checked")
	}
	s.httpProxy = httpproxy.NewHTTPProxyServer(nil, "tunnel.example.test", "example.test", 443, nil, nil)
	c.protocol = "http"
	if err := s.registerHTTPClient(c, "requested-name"); err == nil || c.subdomain != "" {
		t.Fatal("subdomain allocated while ownership could not be checked")
	}
}

func TestIncompatibleRegistrationCannotReplaceOrPublishSession(t *testing.T) {
	for _, protocol := range []string{"tcp", "http", "udp"} {
		for _, version := range []string{"", "8.0.0", "10.0.0"} {
			t.Run(protocol+"/"+version, func(t *testing.T) {
				s := sessionTestServer()
				active := testClientSession(s, "active", "active-key")
				active.generation = 1
				s.clients[active.clientID] = active
				candidate := testClientSession(s, "", "")
				var wire bytes.Buffer
				candidate.enc = &jsonWriter{enc: tunnel.NewEncoder(&wire)}
				_, err := s.prepareClient(candidate, tunnel.Message{Version: version, ClientID: active.clientID,
					Key: active.key, Generation: 2, Protocol: protocol})
				if !errors.Is(err, tunnel.ErrIncompatibleVersion) {
					t.Fatalf("incompatible registration accepted or wrong error: %v", err)
				}
				_ = s.rejectClient(candidate, err.Error())
				var response tunnel.Message
				if err := tunnel.NewDecoder(&wire).Decode(&response); err != nil || response.Type != "error" || response.Version != tunnel.Version || !strings.Contains(response.Error, "update both") {
					t.Fatalf("missing actionable versioned wire error: %+v %v", response, err)
				}
				if s.getClient(active.clientID) != active || len(s.clients) != 1 || candidate.key != "" {
					t.Fatal("incompatible registration mutated session ownership")
				}
				select {
				case <-active.done:
					t.Fatal("incompatible registration closed the active session")
				default:
				}
			})
		}
	}
}
