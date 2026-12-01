package mailer

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNewNormalizesGmailAppPassword(t *testing.T) {
	m := New(Config{
		Enabled:  true,
		Host:     " smtp.gmail.com ",
		Port:     587,
		User:     " sender@gmail.com ",
		Password: " abcd efgh ijkl mnop ",
	})

	if !m.Enabled() {
		t.Fatal("valid Gmail SMTP settings should enable mail")
	}
	if m.cfg.Password != "abcdefghijklmnop" {
		t.Fatalf("App Password was not normalized: got %q", m.cfg.Password)
	}
	if m.cfg.From != "sender@gmail.com" {
		t.Fatalf("empty From should default to SMTP_USER, got %q", m.cfg.From)
	}
	if m.cfg.Port != 587 {
		t.Fatalf("configured Gmail STARTTLS port changed: got %d", m.cfg.Port)
	}
}

func TestQueueFullDoesNotConsumeQuota(t *testing.T) {
	m := &Mailer{
		cfg:     Config{Enabled: true, DailyLimit: 10},
		queue:   make(chan Message, 1),
		perAddr: map[string][]time.Time{},
	}
	m.queue <- Message{To: "already-queued@example.com"}

	err := m.Queue(Message{To: "new-recipient@example.com", Subject: "test"})
	if !errors.Is(err, ErrQueueFull) {
		t.Fatalf("Queue() error = %v, want ErrQueueFull", err)
	}
	if got := m.QuotaLeft(); got != 10 {
		t.Fatalf("full queue consumed daily quota: QuotaLeft() = %d, want 10", got)
	}
	if got := len(m.perAddr["new-recipient@example.com"]); got != 0 {
		t.Fatalf("full queue consumed recipient quota: got %d reservations", got)
	}
}

func TestQueueBuildRejectsBeforeBuildingAndRecordsOnSuccess(t *testing.T) {
	m := &Mailer{
		cfg:     Config{Enabled: true, DailyLimit: 2},
		queue:   make(chan Message, 1),
		perAddr: map[string][]time.Time{},
	}
	m.queue <- Message{To: "already-queued@example.com"}
	built := false
	err := m.QueueBuild("recipient@example.com", func() (Message, error) {
		built = true
		return Message{Subject: "must not be built"}, nil
	})
	if !errors.Is(err, ErrQueueFull) || built {
		t.Fatalf("full queue: err=%v, builder-called=%v; want ErrQueueFull and no builder", err, built)
	}
	if got := m.QuotaLeft(); got != 2 {
		t.Fatalf("full queue consumed quota: remaining=%d, want 2", got)
	}
	<-m.queue
	err = m.QueueBuild("recipient@example.com", func() (Message, error) {
		built = true
		return Message{Subject: "built"}, nil
	})
	if err != nil || !built {
		t.Fatalf("accepted message: err=%v, builder-called=%v", err, built)
	}
	if got := len(m.perAddr["recipient@example.com"]); got != 1 {
		t.Fatalf("accepted message did not reserve recipient quota: got %d", got)
	}
	if got := m.QuotaLeft(); got != 1 {
		t.Fatalf("accepted message did not reserve daily quota: remaining=%d, want 1", got)
	}
}

func TestQueueBuildBuilderFailureDoesNotConsumeQuota(t *testing.T) {
	m := &Mailer{
		cfg:     Config{Enabled: true, DailyLimit: 2},
		queue:   make(chan Message, 1),
		perAddr: map[string][]time.Time{},
	}
	wantErr := errors.New("builder failed")
	err := m.QueueBuild("recipient@example.com", func() (Message, error) {
		return Message{}, wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("QueueBuild() error = %v, want builder error", err)
	}
	if got := m.QuotaLeft(); got != 2 || len(m.perAddr["recipient@example.com"]) != 0 || len(m.queue) != 0 {
		t.Fatalf("builder failure changed delivery state: quota=%d recipient=%d queued=%d", got, len(m.perAddr["recipient@example.com"]), len(m.queue))
	}
}

func TestQueueBuildQuotaRejectsBeforeBuilding(t *testing.T) {
	m := &Mailer{cfg: Config{Enabled: true, DailyLimit: 1}, queue: make(chan Message, 1), perAddr: map[string][]time.Time{}, sent: []time.Time{time.Now()}}
	built := false
	err := m.QueueBuild("recipient@example.com", func() (Message, error) {
		built = true
		return Message{}, nil
	})
	if !errors.Is(err, ErrQuota) || built {
		t.Fatalf("quota check: err=%v, builder-called=%v; want ErrQuota and no builder", err, built)
	}
}

func TestQueueBuildRecipientLimitRejectsBeforeBuilding(t *testing.T) {
	now := time.Now()
	recent := []time.Time{now, now, now, now, now, now}
	m := &Mailer{
		cfg:     Config{Enabled: true, DailyLimit: 10},
		queue:   make(chan Message, 1),
		perAddr: map[string][]time.Time{"recipient@example.com": recent},
	}
	built := false
	err := m.QueueBuild("recipient@example.com", func() (Message, error) {
		built = true
		return Message{}, nil
	})
	if !errors.Is(err, ErrRateLimited) || built {
		t.Fatalf("recipient check: err=%v, builder-called=%v; want ErrRateLimited and no builder", err, built)
	}
}

func TestBuildEncodesBilingualMessageAsMIMEAlternative(t *testing.T) {
	m := &Mailer{cfg: Config{From: "sender@gmail.com", FromName: "ProxVN"}}
	msg := Message{
		To:      "recipient@example.com",
		Subject: "Xác thực email",
		Text:    "Mở link để xác thực",
		HTML:    "<p>Verify email</p>",
	}
	raw, err := m.build(msg)
	if err != nil {
		t.Fatalf("build MIME message: %v", err)
	}
	for _, want := range []string{
		`From: "ProxVN" <sender@gmail.com>`,
		"To: recipient@example.com",
		"Subject: =?utf-8?",
		"MIME-Version: 1.0",
		"multipart/alternative; boundary=\"pvn-",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Type: text/html; charset=utf-8",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("MIME message missing %q:\n%s", want, raw)
		}
	}
}

func TestQueueDisabledAndInvalidRecipient(t *testing.T) {
	disabled := New(Config{})
	if err := disabled.Queue(Message{To: "recipient@example.com"}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled Queue() error = %v, want ErrDisabled", err)
	}

	active := &Mailer{
		cfg:     Config{Enabled: true, DailyLimit: 10},
		queue:   make(chan Message, 1),
		perAddr: map[string][]time.Time{},
	}
	if err := active.Queue(Message{To: "not-an-address"}); !errors.Is(err, ErrBadAddress) {
		t.Fatalf("invalid recipient Queue() error = %v, want ErrBadAddress", err)
	}
	if got := active.QuotaLeft(); got != 10 {
		t.Fatalf("invalid recipient consumed quota: QuotaLeft() = %d, want 10", got)
	}
}
