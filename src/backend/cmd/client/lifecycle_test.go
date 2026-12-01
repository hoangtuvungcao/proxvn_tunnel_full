package main

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"proxvn/backend/internal/tunnel"
)

type countedCloseConn struct {
	net.Conn
	closes int32
}

func (c *countedCloseConn) Close() error {
	atomic.AddInt32(&c.closes, 1)
	return c.Conn.Close()
}

func testControlSession(t *testing.T) (*controlSession, *countedCloseConn) {
	t.Helper()
	conn, peer := net.Pipe()
	counted := &countedCloseConn{Conn: conn}
	t.Cleanup(func() { _ = conn.Close(); _ = peer.Close() })
	go func() { _, _ = io.Copy(io.Discard, peer) }()
	return newControlSession(counted), counted
}

func TestCloseControlIsIdempotentWithConcurrentProducers(t *testing.T) {
	session, conn := testControlSession(t)
	c := &client{controlSession: session}
	var workers sync.WaitGroup
	workers.Add(1)
	go func() { defer workers.Done(); c.trafficLoop(session) }()
	for i := 0; i < 32; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := 0; j < 50; j++ {
				atomic.StoreInt64(&session.pingSent, time.Now().UnixNano())
				c.recordPingReply(session)
				c.closeControl()
			}
		}()
	}
	workers.Wait()
	if got := atomic.LoadInt32(&conn.closes); got != 1 {
		t.Fatalf("connection closed %d times, want once", got)
	}
	select {
	case <-session.done:
	default:
		t.Fatal("session cancellation was not signalled")
	}
	// Finishing producers may still publish to these channels after done is
	// closed. They must remain open until the session itself is collected.
	select {
	case session.statusCh <- trafficStats{}:
	default:
	}
	select {
	case session.pingCh <- 0:
	default:
	}
	(&client{}).closeControl() // Stopping before the first connection is safe.
}

func TestStaleHeartbeatTimeoutCannotCloseReplacement(t *testing.T) {
	previous, oldConn := testControlSession(t)
	current, newConn := testControlSession(t)
	c := &client{controlSession: current}
	atomic.StoreInt64(&previous.pingSent, 1)
	c.waitForPong(previous, 1, time.Millisecond)
	if got := atomic.LoadInt32(&oldConn.closes); got != 1 {
		t.Fatalf("timed-out old connection closes=%d", got)
	}
	if got := atomic.LoadInt32(&newConn.closes); got != 0 {
		t.Fatalf("stale timeout closed replacement %d times", got)
	}
	if c.currentControlSession() != current {
		t.Fatal("stale timeout replaced the active session")
	}
	select {
	case <-current.done:
		t.Fatal("stale timeout cancelled the replacement session")
	default:
	}
	c.closeControl()
}

func TestHeartbeatReplyAndCancellationStopTimeout(t *testing.T) {
	for _, replied := range []bool{false, true} {
		session, conn := testControlSession(t)
		c := &client{controlSession: session}
		sent := time.Now().UnixNano()
		atomic.StoreInt64(&session.pingSent, sent)
		if replied {
			c.recordPingReply(session)
			c.waitForPong(session, sent, time.Millisecond)
			if got := atomic.LoadInt32(&conn.closes); got != 0 {
				t.Fatal("heartbeat reply did not prevent timeout")
			}
		} else {
			c.closeControl()
			returned := make(chan struct{})
			go func() { c.waitForPong(session, sent, time.Hour); close(returned) }()
			select {
			case <-returned:
			case <-time.After(time.Second):
				t.Fatal("heartbeat timeout worker leaked after cancellation")
			}
		}
		c.closeControl()
	}
}

func TestControlSendsRaceSafelyWithReconnectAndClose(t *testing.T) {
	c := &client{state: tunnel.NewStateMachine(), ctrlQueue: tunnel.NewControlMessageQueue()}
	for _, state := range []tunnel.ConnState{tunnel.StateConnecting, tunnel.StateTLSHandshake, tunnel.StateAuthenticating, tunnel.StateRegistering, tunnel.StateActive} {
		if err := c.state.TransitionTo(state); err != nil {
			t.Fatal(err)
		}
	}
	var senders sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 4; i++ {
		senders.Add(1)
		go func() {
			defer senders.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = c.sendControlMessage(tunnel.Message{Type: "pong"})
				}
			}
		}()
	}
	for i := 0; i < 20; i++ {
		session, _ := testControlSession(t)
		c.controlMu.Lock()
		previous := c.controlSession
		c.controlSession = session
		c.controlMu.Unlock()
		c.closeControlSession(previous)
		c.closeControlSession(session)
	}
	close(stop)
	senders.Wait()
}

func TestProxyDialFailureDoesNotLeakActiveSessions(t *testing.T) {
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	accepted := make(chan struct{})
	go func() {
		conn, err := local.Accept()
		if err == nil {
			_, _ = io.Copy(io.Discard, conn)
			_ = conn.Close()
		}
		close(accepted)
	}()
	session, _ := testControlSession(t)
	c := &client{localAddr: local.Addr().String(), serverAddr: "127.0.0.1:0", protocol: "tcp", controlSession: session}
	c.handleProxy("proxy-test")
	if got := atomic.LoadInt64(&c.activeSessions); got != 0 {
		t.Fatalf("failed TLS dial leaked %d active sessions", got)
	}
	if got := atomic.LoadUint64(&c.totalSessions); got != 1 {
		t.Fatalf("total sessions=%d want=1", got)
	}
	select {
	case <-accepted:
	case <-time.After(time.Second):
		t.Fatal("local proxy connection leaked after server dial failure")
	}
	c.closeControl()
}

func TestConnectControlReplacesAndStopsPreviousWorkers(t *testing.T) {
	certificateServer := httptest.NewTLSServer(nil)
	certificate := certificateServer.TLS.Certificates[0]
	certificateServer.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverErrors := make(chan error, 2)
	go func() {
		for i := 0; i < 2; i++ {
			conn, err := listener.Accept()
			if err != nil {
				serverErrors <- err
				return
			}
			go func() {
				defer conn.Close()
				decoder := tunnel.NewDecoder(conn)
				var register tunnel.Message
				if err := decoder.Decode(&register); err != nil {
					serverErrors <- err
					return
				}
				// An empty key avoids writing a real persisted client session.
				if err := tunnel.NewEncoder(conn).Encode(tunnel.Message{Type: "registered", Version: tunnel.Version, Protocol: "tcp", RemotePort: 12345}); err != nil {
					serverErrors <- err
					return
				}
				_, _ = io.Copy(io.Discard, conn)
				serverErrors <- nil
			}()
		}
	}()
	c := &client{
		serverAddr:         listener.Addr().String(),
		localAddr:          "127.0.0.1:8080",
		protocol:           "tcp",
		insecureSkipVerify: true,
		state:              tunnel.NewStateMachine(),
		ctrlQueue:          tunnel.NewControlMessageQueue(),
	}
	defer c.closeControl()
	if err := c.connectControl(); err != nil {
		t.Fatal(err)
	}
	first := c.currentControlSession()
	if err := c.state.TransitionTo(tunnel.StateReconnecting); err != nil {
		t.Fatal(err)
	}
	if err := c.connectControl(); err != nil {
		t.Fatal(err)
	}
	second := c.currentControlSession()
	if second == first || second.statusCh == first.statusCh || second.pingCh == first.pingCh {
		t.Fatal("reconnect reused the previous session's resources")
	}
	select {
	case <-first.done:
	default:
		t.Fatal("reconnect did not cancel previous workers")
	}
	previousStopped := make(chan struct{})
	go func() { first.workers.Wait(); close(previousStopped) }()
	select {
	case <-previousStopped:
	case <-time.After(time.Second):
		t.Fatal("previous session's workers leaked after reconnect")
	}
	c.closeControl()
	c.closeControl()
	second.workers.Wait()
	for i := 0; i < 2; i++ {
		select {
		case err := <-serverErrors:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("registration connection leaked")
		}
	}
}

func TestConnectControlRejectsIncompatibleServerBeforeActivation(t *testing.T) {
	certificateServer := httptest.NewTLSServer(nil)
	certificate := certificateServer.TLS.Certificates[0]
	certificateServer.Close()
	for _, version := range []string{"", "8.0.0", "10.0.0"} {
		t.Run(version, func(t *testing.T) {
			listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
				Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12,
			})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					done <- err
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				var register tunnel.Message
				if err := tunnel.NewDecoder(conn).Decode(&register); err != nil {
					done <- err
					return
				}
				done <- tunnel.NewEncoder(conn).Encode(tunnel.Message{Type: "registered", Version: version,
					Protocol: "tcp", RemotePort: 12345, Key: "must-not-be-published"})
			}()
			c := &client{serverAddr: listener.Addr().String(), localAddr: "127.0.0.1:8080", protocol: "tcp",
				insecureSkipVerify: true, state: tunnel.NewStateMachine(), ctrlQueue: tunnel.NewControlMessageQueue()}
			defer c.closeControl()
			if err := c.connectControl(); !errors.Is(err, tunnel.ErrIncompatibleVersion) {
				t.Fatalf("incompatible server accepted or wrong error: %v", err)
			}
			if c.key != "" || c.remotePort != 0 {
				t.Fatal("incompatible server's session state was published")
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("test server did not stop")
			}
		})
	}
}
