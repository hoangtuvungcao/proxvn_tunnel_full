package mailer

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func smtpTestMailer(t *testing.T, serve func(net.Conn)) *Mailer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		serve(conn)
	}()
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	return &Mailer{cfg: Config{Host: host, Port: n, From: "sender@example.test", User: "sender@example.test", Password: "test-password"}}
}

func TestSMTPContextCancellationInterruptsGreeting(t *testing.T) {
	accepted := make(chan struct{})
	m := smtpTestMailer(t, func(conn net.Conn) {
		close(accepted)
		_, _ = conn.Read(make([]byte, 1))
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- m.deliver(ctx, Message{To: "recipient@example.test", Subject: "test", Text: "test"}) }()
	select {
	case <-accepted:
	case <-time.After(time.Second):
		t.Fatal("SMTP connection was not established")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled SMTP delivery succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled context did not interrupt stalled SMTP greeting")
	}
}

func TestSMTPRefusesAuthenticationWithoutSTARTTLS(t *testing.T) {
	nextCommand := make(chan string, 1)
	m := smtpTestMailer(t, func(conn net.Conn) {
		_, _ = fmt.Fprint(conn, "220 localhost SMTP test\r\n")
		reader := bufio.NewReader(conn)
		if _, err := reader.ReadString('\n'); err != nil {
			return
		}
		_, _ = fmt.Fprint(conn, "250-localhost\r\n250 AUTH PLAIN\r\n")
		line, _ := reader.ReadString('\n')
		nextCommand <- line
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := m.deliver(ctx, Message{To: "recipient@example.test", Subject: "test", Text: "test"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("SMTP downgrade error = %v", err)
	}
	select {
	case command := <-nextCommand:
		if strings.Contains(strings.ToUpper(command), "AUTH") {
			t.Fatal("credentials sent before TLS")
		}
	case <-time.After(time.Second):
		t.Fatal("SMTP connection was not closed after refusing TLS downgrade")
	}
}

func TestBuildRejectsUnsubscribeHeaderInjection(t *testing.T) {
	m := &Mailer{cfg: Config{From: "sender@example.test", FromName: "ProxVN"}}
	for _, unsubscribe := range []string{
		"https://example.test/unsubscribe\r\nBcc: attacker@example.test",
		"https://example.test/> <mailto:attacker@example.test",
		"javascript:alert(1)",
		"https://attacker@example.test/unsubscribe",
	} {
		if _, err := m.build(Message{To: "recipient@example.test", Subject: "test", Bulk: true, UnsubscribeURL: unsubscribe}); err == nil {
			t.Errorf("invalid unsubscribe URL accepted: %q", unsubscribe)
		}
	}
}
