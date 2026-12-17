package http

import (
	"bytes"
	"net"
	"testing"
)

func TestProxyV2Header(t *testing.T) {
	src := &net.TCPAddr{IP: net.ParseIP("203.0.113.9"), Port: 51000}
	dst := &net.TCPAddr{IP: net.ParseIP("198.51.100.1"), Port: 443}
	h := proxyV2Header(src, dst)
	want := append(append([]byte(nil), proxyV2Sig...), 0x21, 0x11, 0, 12,
		203, 0, 113, 9, 198, 51, 100, 1, 0xC7, 0x38, 0x01, 0xBB)
	if !bytes.Equal(h, want) {
		t.Fatalf("v4 header\n got %x\nwant %x", h, want)
	}
	src6 := &net.TCPAddr{IP: net.ParseIP("2001:db8::1"), Port: 1}
	dst6 := &net.TCPAddr{IP: net.ParseIP("2001:db8::2"), Port: 443}
	h = proxyV2Header(src6, dst6)
	if len(h) != 16+36 || h[13] != 0x21 || h[15] != 36 {
		t.Fatalf("v6 header %x", h)
	}
	// v4-mapped addresses are sent as IPv4
	if h = proxyV2Header(&net.TCPAddr{IP: net.ParseIP("::ffff:203.0.113.9"), Port: 1}, dst); h[13] != 0x11 {
		t.Fatalf("mapped header %x", h)
	}
}

func TestOwnsName(t *testing.T) {
	p := &HTTPProxyServer{siteDomain: "proxvn.io.vn", baseDomain: "proxvn.io.vn"}
	for name, want := range map[string]bool{
		"proxvn.io.vn":        true,
		"app.proxvn.io.vn":    true,
		"APP.ProxVN.io.vn.":   true,
		"evilproxvn.io.vn":    false,
		"novawaf.tech":        false,
		"shop.example.com":    false,
		"proxvn.io.vn.evil.x": false,
	} {
		if got := p.ownsName(name); got != want {
			t.Errorf("ownsName(%q) = %v; want %v", name, got, want)
		}
	}
}
