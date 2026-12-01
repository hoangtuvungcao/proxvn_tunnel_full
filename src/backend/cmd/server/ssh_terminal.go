package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	httpproxy "proxvn/backend/internal/http"

	"golang.org/x/crypto/ssh"
	"rsc.io/qr"
)

// sshTerminal is the user's ssh window. Producers (request log, notices)
// never block: lines go through a bounded queue drained by one writer, and
// are dropped when the user's terminal cannot keep up.
type sshTerminal struct {
	ctx      context.Context
	out      chan string
	pending  atomic.Int64
	dropped  atomic.Int64
	mu       sync.Mutex
	ch       ssh.Channel
	pty      bool
	attached chan struct{}
	once     sync.Once
}

func newSSHTerminal(ctx context.Context) *sshTerminal {
	t := &sshTerminal{ctx: ctx, out: make(chan string, 512), attached: make(chan struct{})}
	go t.writer()
	return t
}

func (t *sshTerminal) attach(ch ssh.Channel, pty bool) {
	t.once.Do(func() {
		t.mu.Lock()
		t.ch, t.pty = ch, pty
		t.mu.Unlock()
		close(t.attached)
	})
}

func (t *sshTerminal) isPTY() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.pty
}

func (t *sshTerminal) print(s string) {
	t.pending.Add(1)
	select {
	case t.out <- s:
	default:
		t.pending.Add(-1)
		t.dropped.Add(1)
	}
}

// flush waits until queued output was written (bounded).
func (t *sshTerminal) flush(timeout time.Duration) {
	select {
	case <-t.attached:
	default:
		return
	}
	deadline := time.Now().Add(timeout)
	for t.pending.Load() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
}

func (t *sshTerminal) writer() {
	select {
	case <-t.attached:
	case <-t.ctx.Done():
		return
	}
	t.mu.Lock()
	ch, pty := t.ch, t.pty
	t.mu.Unlock()
	for {
		select {
		case s := <-t.out:
			if n := t.dropped.Swap(0); n > 0 {
				s = fmt.Sprintf("  … %d log lines skipped (terminal too slow)\n", n) + s
			}
			if pty {
				s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
			}
			_, err := io.WriteString(ch, s)
			t.pending.Add(-1)
			if err != nil {
				return
			}
		case <-t.ctx.Done():
			return
		}
	}
}

// ---- request log ------------------------------------------------------------

type ringItem struct {
	Seq uint64 `json:"seq"`
	httpproxy.RequestLog
}

type requestRing struct {
	mu    sync.Mutex
	items []ringItem
	size  int
	seq   uint64
}

func newRequestRing(size int) *requestRing { return &requestRing{size: size} }

func (r *requestRing) add(l httpproxy.RequestLog) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	r.items = append(r.items, ringItem{Seq: r.seq, RequestLog: l})
	if len(r.items) > r.size {
		r.items = append(r.items[:0:0], r.items[len(r.items)-r.size:]...)
	}
}

func (r *requestRing) since(after uint64) []ringItem {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]ringItem, 0, len(r.items))
	for _, it := range r.items {
		if it.Seq > after {
			out = append(out, it)
		}
	}
	return out
}

// observe records a request for the inspector and prints it live.
func (t *sshTunnel) observe(l httpproxy.RequestLog) {
	t.reqs.add(l)
	if o := t.opts.Load(); o != nil && o.NoLog {
		return
	}
	t.term.print(formatRequestLine(l, t.term.isPTY()))
}

func formatRequestLine(l httpproxy.RequestLog, color bool) string {
	ts := l.Time.Format("15:04:05")
	switch l.Method {
	case "TCP", "TLS":
		return fmt.Sprintf("  %s  %-4s  %s  %s\n", ts, l.Method, l.ClientIP, l.URI)
	}
	uri := l.URI
	if len(uri) > 60 {
		uri = uri[:57] + "..."
	}
	status := strconv.Itoa(l.Status)
	if color {
		c := "32" // 2xx green
		switch {
		case l.Status >= 500:
			c = "31"
		case l.Status >= 400:
			c = "33"
		case l.Status >= 300:
			c = "36"
		}
		status = "\x1b[" + c + "m" + status + "\x1b[0m"
	}
	line := fmt.Sprintf("  %s  %-7s %s  %-60s %6dms  %8s  %s", ts, l.Method, status, uri, l.DurationMS, humanBytes(uint64(max(l.Bytes, 0))), l.ClientIP) // #nosec G115 -- clamped
	if l.Note != "" {
		line += "  (" + l.Note + ")"
	}
	return line + "\n"
}

// ---- QR code ----------------------------------------------------------------

// renderQR draws a QR code with half-block characters (two modules per
// line). Light modules are printed filled, which reads correctly on the
// usual dark terminal background.
func renderQR(text string) string {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return ""
	}
	const quiet = 2
	dark := func(x, y int) bool {
		if x < 0 || y < 0 || x >= code.Size || y >= code.Size {
			return false
		}
		return code.Black(x, y)
	}
	var b strings.Builder
	for y := -quiet; y < code.Size+quiet; y += 2 {
		b.WriteString("  ")
		for x := -quiet; x < code.Size+quiet; x++ {
			top, bottom := !dark(x, y), !dark(x, y+1)
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

// ---- banner and help --------------------------------------------------------

// humanDuration prints "60 min" / "2 h" instead of Go's "1h0m0s".
func humanDuration(d time.Duration, vi bool) string {
	unitH, unitM := "h", "min"
	if vi {
		unitH, unitM = "giờ", "phút"
	}
	switch {
	case d >= 2*time.Hour && d%time.Hour == 0:
		return fmt.Sprintf("%d %s", int(d/time.Hour), unitH)
	case d%time.Minute == 0:
		return fmt.Sprintf("%d %s", int(d/time.Minute), unitM)
	default:
		return d.Round(time.Second).String()
	}
}

func (g *sshGateway) commandHost() string {
	if host := g.s.tunnelHost(); host != "" {
		return host
	}
	return g.s.advertisedPublicHost()
}

// portFlag repeats the port the user actually connected to.
func (t *sshTunnel) portFlag() string {
	_, port, err := net.SplitHostPort(t.nc.LocalAddr().String())
	if err != nil || port == "22" {
		return ""
	}
	return "-p " + port + " "
}

func (t *sshTunnel) publicURL() string {
	s := t.g.s
	t.mu.Lock()
	session := t.session
	t.mu.Unlock()
	if session == nil {
		return ""
	}
	switch session.protocol {
	case "tcp":
		return "tcp://" + net.JoinHostPort(s.advertisedPublicHost(), strconv.Itoa(session.publicPort))
	case "tls":
		host := session.subdomain + "." + s.httpBaseDomain()
		if p := s.cfg.Server.HTTPPort; p != 443 && p > 0 {
			host = net.JoinHostPort(host, strconv.Itoa(p))
		}
		return "tls://" + host
	default:
		u := "https://" + session.subdomain + "." + s.httpBaseDomain()
		if p := s.cfg.Server.HTTPPort; p != 443 && p > 0 {
			u += ":" + strconv.Itoa(p)
		}
		return u
	}
}

func (g *sshGateway) bannerText(t *sshTunnel) string {
	vi := t.vi()
	tr := func(en, v string) string {
		if vi {
			return v
		}
		return en
	}
	s := g.s
	t.mu.Lock()
	session := t.session
	t.mu.Unlock()
	opts := t.opts.Load()
	public := t.publicURL()
	host, pf := g.commandHost(), t.portFlag()

	var b strings.Builder
	who := tr("anonymous", "ẩn danh")
	if !t.anonymous() {
		who = tr("account ", "tài khoản ") + t.user
	}
	fmt.Fprintf(&b, "\n  ProxVN SSH tunnel · %s · %s\n\n", session.protocol, who)
	fmt.Fprintf(&b, "  %-14s %s\n", tr("Public URL", "URL công khai"), public)
	if t.anonymous() {
		p := s.sshAnonPolicy()
		fmt.Fprintf(&b, "  %-14s %s · %s/s · %s\n", tr("Limits", "Giới hạn"), humanDuration(p.ttl, vi), humanBytes(uint64(max(p.bytesPerSec, 0))), humanBytes(uint64(max(p.quotaBytes, 0)))) // #nosec G115 -- clamped
		if session.warn {
			fmt.Fprintf(&b, "  %-14s %s\n", "", tr("Browser visitors see a safety warning page first.", "Người xem bằng trình duyệt sẽ thấy trang cảnh báo an toàn trước."))
		}
	} else {
		fmt.Fprintf(&b, "  %-14s %s\n", tr("Limits", "Giới hạn"), tr("none (no time limit, no warning page)", "không (không giới hạn thời gian, không trang cảnh báo)"))
	}
	if sum := opts.Summary(); len(sum) > 0 {
		fmt.Fprintf(&b, "  %-14s %s\n", tr("Options", "Tùy chọn"), strings.Join(sum, " · "))
	}
	for _, p := range t.optProblems {
		fmt.Fprintf(&b, "  ! %s\n", p)
	}
	if opts != nil && opts.QR && public != "" {
		b.WriteString("\n" + renderQR(public))
	}
	if session.protocol == "http" {
		fmt.Fprintf(&b, "\n  %s\n    ssh %s-L4300:localhost:4300 -R0:localhost:3000 %s  →  http://localhost:4300\n",
			tr("Web inspector (add -L4300:localhost:4300):", "Xem request trên web (thêm -L4300:localhost:4300):"), pf, host)
	}
	if t.anonymous() {
		fmt.Fprintf(&b, "\n  %s\n    ssh %s-R %s:80:localhost:3000 pvn_KEY@%s\n",
			tr("Use an API key to remove limits and the warning page and pick a subdomain:", "Dùng API key để bỏ giới hạn, bỏ trang cảnh báo và chọn subdomain riêng:"),
			pf, tr("myname", "tenban"), host)
	}
	fmt.Fprintf(&b, "\n  %s\n\n", tr("Ctrl+C to stop. Requests:", "Ctrl+C để dừng. Request:"))
	return b.String()
}

func (g *sshGateway) helpText(t *sshTunnel, reason string) string {
	host, pf := g.commandHost(), t.portFlag()
	if t.vi() {
		return fmt.Sprintf(`
  ProxVN: %[1]s

  Cách dùng:
    ssh %[2]s-R0:localhost:3000 %[3]s              HTTP ẩn danh
    ssh %[2]s-R0:localhost:22 tcp@%[3]s         TCP ẩn danh
    ssh %[2]s-R0:localhost:3000 login@%[3]s     nhập API key
    ssh %[2]s-R0:localhost:8443 tls+login@%[3]s TLS đầu-cuối (cần API key)

  Tùy chọn (đặt sau host): b:user:pass  k:token  w:1.2.3.0/24  a:Header:giá-trị
    u:Header:giá-trị  r:Header  co  x:xff  x:localtls  x:passpreflight  x:nolog  qr

`, reason, pf, host)
	}
	return fmt.Sprintf(`
  ProxVN: %[1]s

  Usage:
    ssh %[2]s-R0:localhost:3000 %[3]s              anonymous HTTP
    ssh %[2]s-R0:localhost:22 tcp@%[3]s         anonymous TCP
    ssh %[2]s-R0:localhost:3000 login@%[3]s     enter an API key
    ssh %[2]s-R0:localhost:8443 tls+login@%[3]s end-to-end TLS (API key)

  Options (after the host): b:user:pass  k:token  w:1.2.3.0/24  a:Header:value
    u:Header:value  r:Header  co  x:xff  x:localtls  x:passpreflight  x:nolog  qr

`, reason, pf, host)
}
