package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"proxvn/backend/internal/tunnel"
)

type discoveryIntegrationSpec struct {
	URL       string
	Addresses []string
	Pins      []string
}

func discoveryIntegrationCertificate(t *testing.T, serial int64) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestDiscoveryReconnectAuthenticatedHTTPSIntegration(t *testing.T) {
	if child := os.Getenv("PROXVN_DISCOVERY_INTEGRATION_CHILD"); child != "" {
		var spec discoveryIntegrationSpec
		if err := json.Unmarshal([]byte(child), &spec); err != nil {
			t.Fatal(err)
		}
		c := &client{serverAddr: defaultServerAddr, discoveryURL: spec.URL, clientID: "discovery-integration", localAddr: "127.0.0.1:3000", protocol: "tcp", token: "integration-token-never-before-tls", state: tunnel.NewStateMachine(), ctrlQueue: tunnel.NewControlMessageQueue()}
		defer c.closeControl()
		var previous *controlSession
		for index := range 2 {
			if err := c.connectControl(); err != nil {
				t.Fatalf("connect endpoint %d: %v", index+1, err)
			}
			session := c.currentControlSession()
			wantPins := spec.Pins[index:]
			wantPublic := "public-first.example.test:15379"
			if index == 1 {
				wantPublic = "[2001:db8::40]:15380"
			}
			if session.endpoint.address != spec.Addresses[index] || !reflect.DeepEqual(session.endpoint.pins, wantPins) || c.publicHost != wantPublic {
				t.Fatalf("endpoint %d: endpoint=%+v public=%q", index+1, session.endpoint, c.publicHost)
			}
			if previous != nil {
				select {
				case <-previous.done:
				default:
					t.Fatal("reconnect left previous control session open")
				}
				if previous.endpoint.address != spec.Addresses[0] || !reflect.DeepEqual(previous.endpoint.pins, spec.Pins) {
					t.Fatal("reconnect mutated the previous session's certificate policy")
				}
			}
			previous = session
		}
		if err := c.connectControl(); !errors.Is(err, errCertChanged) {
			t.Fatalf("unadvertised certificate accepted: %v", err)
		}
		if c.currentControlSession() != previous || c.serverAddr != defaultServerAddr {
			t.Fatal("failed authentication replaced session or mutated configured server")
		}
		return
	}

	registrations := make(chan string, 8)
	failedHandshakes := make(chan struct{}, 8)
	spec := discoveryIntegrationSpec{}
	for index := range 2 {
		certificate := discoveryIntegrationCertificate(t, int64(index+1))
		listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = listener.Close() })
		spec.Addresses = append(spec.Addresses, listener.Addr().String())
		spec.Pins = append(spec.Pins, discoveryPinFor(certificate.Certificate[0]))
		go func(index int) {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				go func() {
					defer conn.Close()
					_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
					if err := conn.(*tls.Conn).Handshake(); err != nil {
						failedHandshakes <- struct{}{}
						return
					}
					var message tunnel.Message
					if err := tunnel.NewDecoder(conn).Decode(&message); err != nil {
						return
					}
					registrations <- fmt.Sprintf("%d:%s:%s", index, message.Type, message.Token)
					host := "public-first.example.test"
					if index == 1 {
						host = "2001:db8::40"
					}
					if err := tunnel.NewEncoder(conn).Encode(tunnel.Message{Type: "registered", Version: tunnel.Version, Protocol: "tcp", PublicHost: host, RemotePort: 15379 + index}); err != nil {
						return
					}
					_ = conn.SetDeadline(time.Time{})
					_, _ = io.Copy(io.Discard, conn)
				}()
			}
		}(index)
	}
	var requests atomic.Int32
	discovery := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stage := requests.Add(1)
		address, pins := spec.Addresses[0], spec.Pins
		if stage > 1 {
			pins = spec.Pins[1:]
		}
		if stage == 2 {
			address = spec.Addresses[1]
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"version": 1, "tunnel_addr": address, "cert_pins": pins}})
	}))
	defer discovery.Close()
	spec.URL = discovery.URL + "/api/public/connection"
	certificateFile := filepath.Join(t.TempDir(), "discovery-root.pem")
	if err := os.WriteFile(certificateFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: discovery.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestDiscoveryReconnectAuthenticatedHTTPSIntegration$", "-test.count=1")
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "SSL_CERT_FILE=") && !strings.HasPrefix(entry, "SSL_CERT_DIR=") && !strings.HasPrefix(entry, "PROXVN_DISCOVERY_INTEGRATION_CHILD=") {
			command.Env = append(command.Env, entry)
		}
	}
	command.Env = append(command.Env, "SSL_CERT_FILE="+certificateFile, "SSL_CERT_DIR="+t.TempDir(), "PROXVN_DISCOVERY_INTEGRATION_CHILD="+string(encoded))
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("real HTTPS/TLS child: %v\n%s", err, output)
	}
	for index := range 2 {
		select {
		case got := <-registrations:
			if want := fmt.Sprintf("%d:register:integration-token-never-before-tls", index); got != want {
				t.Fatalf("registration=%q; want %q", got, want)
			}
		default:
			t.Fatalf("endpoint %d did not receive authenticated registration", index)
		}
	}
	select {
	case got := <-registrations:
		t.Fatalf("token sent to certificate-mismatched endpoint: %s", got)
	default:
	}
	select {
	case <-failedHandshakes:
	default:
		t.Fatal("tampered certificate did not fail its real TLS handshake")
	}
	if requests.Load() != 3 {
		t.Fatalf("reconnect did not freshly discover each connection: %d requests", requests.Load())
	}
}
