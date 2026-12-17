package http

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
)

// EdgeHeader carries a WAF edge's signature for an edge-only tunnel:
// "<unix seconds>.<hex HMAC-SHA256>". The server verifies it (EdgeGate) and
// removes it before the request reaches the owner's app.
const EdgeHeader = "X-ProxVN-Edge"

// EdgeOnly is implemented by sessions that only accept signed edge traffic.
type EdgeOnly interface{ EdgeOnly() bool }

func isEdgeOnly(c ClientSession) bool {
	e, ok := c.(EdgeOnly)
	return ok && e.EdgeOnly()
}

// ownsName reports whether a TLS server name belongs to ProxVN itself (the
// site, the tunnel zone or its subdomains). Everything else may be handed to
// ExternalTLS.
func (p *HTTPProxyServer) ownsName(sni string) bool {
	h := strings.ToLower(strings.TrimSuffix(stripPort(sni), "."))
	for _, d := range []string{p.siteDomain, p.baseDomain} {
		if d == "" {
			continue
		}
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

// RelayTCP splices a visitor connection to backend, first writing a PROXY
// protocol v2 header so the backend sees the visitor's address. It returns
// false (and leaves c open) when the backend cannot be reached.
func RelayTCP(c net.Conn, backend string, timeout time.Duration) bool {
	up, err := net.DialTimeout("tcp", backend, 5*time.Second)
	if err != nil {
		return false
	}
	go func() {
		defer c.Close()
		defer up.Close()
		if hdr := proxyV2Header(c.RemoteAddr(), c.LocalAddr()); hdr != nil {
			_ = up.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := up.Write(hdr); err != nil {
				return
			}
			_ = up.SetWriteDeadline(time.Time{})
		}
		done := make(chan struct{}, 2)
		go func() { _, _ = io.Copy(up, c); closeWrite(up); done <- struct{}{} }()
		go func() { _, _ = io.Copy(c, up); closeWrite(c); done <- struct{}{} }()
		<-done
		select {
		case <-done:
		case <-time.After(timeout):
		}
	}()
	return true
}

var proxyV2Sig = []byte{0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A}

func proxyV2Header(src, dst net.Addr) []byte {
	s, err1 := netip.ParseAddrPort(src.String())
	d, err2 := netip.ParseAddrPort(dst.String())
	if err1 != nil || err2 != nil {
		return nil
	}
	sa, da := s.Addr().Unmap(), d.Addr().Unmap()
	out := append([]byte(nil), proxyV2Sig...)
	out = append(out, 0x21) // v2, PROXY
	if sa.Is4() && da.Is4() {
		out = append(out, 0x11, 0, 12) // TCP over IPv4, 12 bytes
		a, b := sa.As4(), da.As4()
		out = append(out, a[:]...)
		out = append(out, b[:]...)
	} else {
		out = append(out, 0x21, 0, 36) // TCP over IPv6, 36 bytes
		a, b := sa.As16(), da.As16()
		out = append(out, a[:]...)
		out = append(out, b[:]...)
	}
	out = binary.BigEndian.AppendUint16(out, s.Port())
	out = binary.BigEndian.AppendUint16(out, d.Port())
	return out
}
