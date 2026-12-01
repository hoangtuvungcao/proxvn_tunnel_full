// Package mailer sends transactional email (verification, password reset,
// security alerts, opt-in announcements) over SMTP. It is built for Gmail
// with an App Password but works with any SMTP relay (Brevo, Zoho, SES …).
package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Config is the SMTP account used to send mail.
type Config struct {
	Enabled  bool
	Host     string // smtp.gmail.com
	Port     int    // 587 (STARTTLS) or 465 (implicit TLS)
	User     string // full Gmail address
	Password string // Gmail App Password (spaces are ignored)
	From     string // defaults to User
	FromName string // display name, e.g. "ProxVN"
	// DailyLimit caps messages per 24 h (Gmail: ~500/day for a free account).
	DailyLimit int
}

// Message is one email. HTML is optional; Text is always sent.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
	// Bulk marks announcements: adds List-Unsubscribe headers and uses the
	// lower-priority part of the daily quota.
	Bulk           bool
	UnsubscribeURL string
}

var (
	ErrDisabled    = errors.New("email is not configured on this server")
	ErrBadAddress  = errors.New("invalid recipient address")
	ErrRateLimited = errors.New("too many emails to this address, try again later")
	ErrQuota       = errors.New("daily email quota reached")
	ErrQueueFull   = errors.New("mail queue is full")
)

// Mailer is safe for concurrent use. Queue() returns immediately; a single
// worker delivers messages in order so a slow SMTP server never blocks a
// request handler.
type Mailer struct {
	cfg   Config
	queue chan Message
	// queueMu serializes producers so capacity can be checked before reserving
	// quota. The worker only removes messages and does not need this lock.
	queueMu sync.Mutex

	mu      sync.Mutex
	perAddr map[string][]time.Time
	sent    []time.Time
}

// New builds a mailer; with an incomplete config it is returned disabled.
func New(cfg Config) *Mailer {
	cfg.Host = strings.TrimSpace(cfg.Host)
	cfg.User = strings.TrimSpace(cfg.User)
	cfg.Password = strings.ReplaceAll(strings.TrimSpace(cfg.Password), " ", "")
	cfg.From = strings.TrimSpace(cfg.From)
	if cfg.From == "" {
		cfg.From = cfg.User
	}
	if cfg.FromName == "" {
		cfg.FromName = "ProxVN"
	}
	if cfg.Port == 0 {
		cfg.Port = 587
	}
	if cfg.DailyLimit <= 0 {
		cfg.DailyLimit = 450
	}
	if cfg.Enabled && (cfg.Host == "" || cfg.User == "" || cfg.Password == "" || validAddress(cfg.From) != nil) {
		log.Printf("[mail] SMTP_ENABLED=true but SMTP_HOST/SMTP_USER/SMTP_PASSWORD/SMTP_FROM is incomplete — email disabled")
		cfg.Enabled = false
	}
	m := &Mailer{cfg: cfg, queue: make(chan Message, 512), perAddr: map[string][]time.Time{}}
	if cfg.Enabled {
		go m.worker()
		log.Printf("[mail] SMTP ready: %s:%d as %s", cfg.Host, cfg.Port, cfg.From)
	}
	return m
}

// Enabled reports whether mail can be sent.
func (m *Mailer) Enabled() bool { return m != nil && m.cfg.Enabled }

// Status is a redacted view of the configuration for the admin console.
func (m *Mailer) Status() map[string]any {
	if m == nil {
		return map[string]any{"enabled": false}
	}
	m.mu.Lock()
	used := m.countSince(&m.sent, 24*time.Hour)
	m.mu.Unlock()
	return map[string]any{
		"enabled": m.cfg.Enabled, "host": m.cfg.Host, "port": m.cfg.Port, "from": m.cfg.From,
		"from_name": m.cfg.FromName, "daily_limit": m.cfg.DailyLimit, "sent_24h": used,
	}
}

// QuotaLeft returns how many messages can still be sent in the current 24 h window.
func (m *Mailer) QuotaLeft() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.DailyLimit - m.countSince(&m.sent, 24*time.Hour)
}

// Queue schedules a message for background delivery. It applies a
// per-recipient limit (6 per hour) so the endpoints that trigger mail cannot
// be used to flood someone's inbox.
func (m *Mailer) Queue(msg Message) error {
	if !m.Enabled() {
		return ErrDisabled
	}
	if err := validAddress(msg.To); err != nil {
		return err
	}
	m.queueMu.Lock()
	defer m.queueMu.Unlock()
	// Queue() is the only producer and all producers hold queueMu. The worker
	// may drain concurrently, so a non-full queue here remains writable below.
	if len(m.queue) == cap(m.queue) {
		return ErrQueueFull
	}
	transactional := !msg.Bulk
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkReservationLocked(msg.To, transactional); err != nil {
		return err
	}
	select {
	case m.queue <- msg:
		m.recordReservationLocked(msg.To, transactional)
		return nil
	default:
		// Do not charge quota unless the message entered the queue.
		return ErrQueueFull
	}
}

// QueueBuild reserves delivery capacity before it runs build. This is useful
// for links that must not be rotated unless their email can be accepted:
// callers should create the new token inside build so queue/quota rejection
// leaves any previously delivered token untouched.
func (m *Mailer) QueueBuild(to string, build func() (Message, error)) error {
	if !m.Enabled() {
		return ErrDisabled
	}
	if err := validAddress(to); err != nil {
		return err
	}
	if build == nil {
		return errors.New("mail message builder is required")
	}

	m.queueMu.Lock()
	defer m.queueMu.Unlock()
	if len(m.queue) == cap(m.queue) {
		return ErrQueueFull
	}

	// Hold the quota lock while building so a concurrent synchronous send
	// cannot consume the quota between the check and queue insertion. No quota
	// is recorded if the builder fails or the enqueue is rejected.
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkReservationLocked(to, true); err != nil {
		return err
	}
	msg, err := build()
	if err != nil {
		return err
	}
	msg.To = to
	msg.Bulk = false
	select {
	case m.queue <- msg:
		m.recordReservationLocked(to, true)
		return nil
	default:
		return ErrQueueFull
	}
}

// Send delivers synchronously (admin test mail, broadcast worker).
func (m *Mailer) Send(ctx context.Context, msg Message) error {
	if !m.Enabled() {
		return ErrDisabled
	}
	if err := validAddress(msg.To); err != nil {
		return err
	}
	if err := m.reserve(msg.To, !msg.Bulk); err != nil {
		return err
	}
	return m.deliver(ctx, msg)
}

func (m *Mailer) worker() {
	for msg := range m.queue {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		err := m.deliver(ctx, msg)
		cancel()
		if err != nil {
			log.Printf("[mail] send to %s failed: %v", maskAddr(msg.To), err)
		} else {
			log.Printf("[mail] sent %q to %s", msg.Subject, maskAddr(msg.To))
		}
	}
}

func (m *Mailer) countSince(list *[]time.Time, window time.Duration) int {
	cut := time.Now().Add(-window)
	l := *list
	i := 0
	for i < len(l) && l[i].Before(cut) {
		i++
	}
	*list = l[i:]
	return len(*list)
}

// reserve books quota. Transactional mail may use the whole daily limit;
// bulk mail stops at 80 % so verification and reset mails keep working.
func (m *Mailer) reserve(to string, transactional bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkReservationLocked(to, transactional); err != nil {
		return err
	}
	m.recordReservationLocked(to, transactional)
	return nil
}

// checkReservationLocked validates quota without consuming any. The caller
// must hold m.mu and call recordReservationLocked only after acceptance.
func (m *Mailer) checkReservationLocked(to string, transactional bool) error {
	limit := m.cfg.DailyLimit
	if !transactional {
		limit = limit * 8 / 10
	}
	if m.countSince(&m.sent, 24*time.Hour) >= limit {
		return ErrQuota
	}
	if transactional {
		key := strings.ToLower(strings.TrimSpace(to))
		l := m.perAddr[key]
		if m.countSince(&l, time.Hour) >= 6 {
			m.perAddr[key] = l
			return ErrRateLimited
		}
	}
	return nil
}

// recordReservationLocked consumes quota after a message is queued or a
// synchronous send is accepted for delivery. The caller must hold m.mu.
func (m *Mailer) recordReservationLocked(to string, transactional bool) {
	now := time.Now()
	if transactional {
		key := strings.ToLower(strings.TrimSpace(to))
		m.perAddr[key] = append(m.perAddr[key], now)
		if len(m.perAddr) > 5000 { // drop stale entries
			for k, v := range m.perAddr {
				if len(v) == 0 || now.Sub(v[len(v)-1]) > time.Hour {
					delete(m.perAddr, k)
				}
			}
		}
	}
	m.sent = append(m.sent, now)
}

// ------------------------------------------------------------------ SMTP

func (m *Mailer) deliver(ctx context.Context, msg Message) error {
	raw, err := m.build(msg)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	d := net.Dialer{Timeout: 15 * time.Second}
	tlsCfg := &tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	if m.cfg.Port == 465 {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connect %s: %w", addr, err)
	}
	// A request may be cancelled before its deadline. Interrupt a stalled SMTP
	// greeting, TLS negotiation or DATA write immediately in that case.
	stopCancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopCancel()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if err := c.Hello("localhost"); err != nil {
		return err
	}
	if m.cfg.Port != 465 {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("server does not offer STARTTLS; refusing to send the password in clear text")
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}
	if err := c.Auth(smtp.PlainAuth("", m.cfg.User, m.cfg.Password, m.cfg.Host)); err != nil {
		return fmt.Errorf("login rejected (check SMTP_USER and the App Password): %w", err)
	}
	if err := c.Mail(m.cfg.From); err != nil {
		return err
	}
	if err := c.Rcpt(msg.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func (m *Mailer) build(msg Message) ([]byte, error) {
	if strings.ContainsAny(m.cfg.From+m.cfg.FromName+msg.To+msg.Subject+msg.UnsubscribeURL, "\r\n") {
		return nil, errors.New("header injection")
	}
	if msg.Bulk && msg.UnsubscribeURL != "" {
		u, err := url.Parse(msg.UnsubscribeURL)
		if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.ContainsAny(msg.UnsubscribeURL, "<>") {
			return nil, errors.New("invalid unsubscribe URL")
		}
	}
	var b bytes.Buffer
	from := mail.Address{Name: m.cfg.FromName, Address: m.cfg.From}
	domain := "localhost"
	if i := strings.LastIndex(m.cfg.From, "@"); i >= 0 {
		domain = m.cfg.From[i+1:]
	}
	h := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	h("From", from.String())
	h("To", msg.To)
	h("Subject", mime.QEncoding.Encode("utf-8", msg.Subject))
	h("Date", time.Now().Format(time.RFC1123Z))
	h("Message-ID", "<"+randHex(16)+"@"+domain+">")
	h("MIME-Version", "1.0")
	if msg.Bulk && msg.UnsubscribeURL != "" {
		h("List-Unsubscribe", "<"+msg.UnsubscribeURL+">")
		h("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
		h("Precedence", "bulk")
	} else {
		h("Auto-Submitted", "auto-generated")
	}
	part := func(ctype, body string) {
		b.WriteString("Content-Type: " + ctype + "; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
		enc := base64.StdEncoding.EncodeToString([]byte(body))
		for len(enc) > 76 {
			b.WriteString(enc[:76] + "\r\n")
			enc = enc[76:]
		}
		b.WriteString(enc + "\r\n")
	}
	if msg.HTML == "" {
		part("text/plain", msg.Text)
		return b.Bytes(), nil
	}
	boundary := "pvn-" + randHex(12)
	h("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n--" + boundary + "\r\n")
	part("text/plain", msg.Text)
	b.WriteString("--" + boundary + "\r\n")
	part("text/html", msg.HTML)
	b.WriteString("--" + boundary + "--\r\n")
	return b.Bytes(), nil
}

// ------------------------------------------------------------------ helpers

func validAddress(a string) error {
	a = strings.TrimSpace(a)
	p, err := mail.ParseAddress(a)
	if err != nil || p.Address != a || strings.ContainsAny(a, "\r\n") {
		return ErrBadAddress
	}
	at := strings.LastIndex(a, "@")
	host := strings.ToLower(a[at+1:])
	if !strings.Contains(host, ".") || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".invalid") {
		return ErrBadAddress
	}
	return nil
}

// Deliverable reports whether an address looks like a real mailbox
// (the bootstrap admin uses admin@localhost, which must never be mailed).
func Deliverable(a string) bool { return validAddress(a) == nil }

func maskAddr(a string) string {
	at := strings.LastIndex(a, "@")
	if at <= 1 {
		return "***"
	}
	return a[:1] + "***" + a[at:]
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
