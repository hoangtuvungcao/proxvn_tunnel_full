package main

// L4 shield integration: the admin settings, the kernel ban mirror and the
// optional external blocklist feed (for example the Honeypot-Lite feed).
// The nftables work itself happens in the privileged proxvn-shield helper;
// this file only validates settings and sends it fixed operations.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/shield"
)

const shieldSettingsKey = "l4_shield"

type shieldSettings struct {
	Enabled bool          `json:"enabled"`
	Mode    string        `json:"mode"`
	Normal  shield.Limits `json:"normal"`
	Attack  shield.Limits `json:"attack"`
	Allow   []string      `json:"allow"`
	Feed    feedSettings  `json:"feed"`
}

// feedSettings: an external list of addresses to drop in the kernel, one IP
// or CIDR per line ("#" comments). Entries expire unless the next fetch
// still lists them.
type feedSettings struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Token   string `json:"token"`
}

type feedStatus struct {
	LastFetch int64  `json:"last_fetch"`
	LastOK    int64  `json:"last_ok"`
	Entries   int    `json:"entries"`
	Error     string `json:"error,omitempty"`
}

type banOp struct {
	ip  string
	ttl int
	ban bool
}

type l4Shield struct {
	client *shield.Client
	banQ   chan banOp

	mu        sync.Mutex
	settings  shieldSettings
	appliedAs string // hash of the last config the helper accepted
	lastErr   string
	feed      feedStatus

	pubMu   sync.Mutex
	pubAt   time.Time
	pubBody gin.H
}

const (
	feedInterval = 10 * time.Minute
	feedTTL      = 45 * 60 // seconds: survives three missed fetches
	feedMaxBody  = 4 << 20
	feedMaxIPs   = 50000
)

func defaultShieldSettings() shieldSettings {
	n, a := shield.DefaultLimits()
	return shieldSettings{Mode: shield.ModeNormal, Normal: n, Attack: a}
}

// startShield loads the settings and keeps the helper in step. It never
// blocks startup: the helper may come up later, or not be installed.
func (s *server) startShield() {
	if s.l4 != nil {
		return
	}
	l := &l4Shield{client: &shield.Client{Socket: strings.TrimSpace(os.Getenv("SHIELD_SOCKET"))}, banQ: make(chan banOp, 65536), settings: defaultShieldSettings()}
	if s.db != nil {
		var st shieldSettings
		if ok, _ := s.db.GetSetting(shieldSettingsKey, &st); ok {
			if st.Mode == "" {
				st.Mode = shield.ModeNormal
			}
			def := defaultShieldSettings()
			if st.Normal == (shield.Limits{}) {
				st.Normal = def.Normal
			}
			if st.Attack == (shield.Limits{}) {
				st.Attack = def.Attack
			}
			l.settings = st
		}
	}
	s.l4 = l
	go s.shieldBanLoop()
	go s.shieldSyncLoop()
	go s.shieldFeedLoop()
}

// shieldConfig turns the admin settings into the helper's config. Ports come
// from the server's own configuration, never from the request.
func (s *server) shieldConfig(st shieldSettings) shield.Config {
	c := shield.Config{Enabled: st.Enabled, Mode: st.Mode, Normal: st.Normal, Attack: st.Attack, Allow: st.Allow}
	if s.cfg != nil {
		sc := s.cfg.Server
		if sc.HTTPPort > 0 && strings.TrimSpace(sc.HTTPDomain) != "" {
			c.PublicTCP = append(c.PublicTCP, shield.PortRange{From: sc.HTTPPort, To: sc.HTTPPort})
		}
		if p := s.cfg.SSH.Port; p > 0 {
			c.PublicTCP = append(c.PublicTCP, shield.PortRange{From: p, To: p})
		}
		if sc.PublicPortStart > 0 && sc.PublicPortEnd >= sc.PublicPortStart {
			r := shield.PortRange{From: sc.PublicPortStart, To: sc.PublicPortEnd}
			c.PublicTCP = append(c.PublicTCP, r)
			c.UDP = append(c.UDP, r)
		}
	}
	if p := s.configuredTunnelPortSafe(); p > 0 {
		c.ClientPort = p
		c.UDP = append(c.UDP, shield.PortRange{From: p, To: p})
	}
	if s.ports != nil {
		c.Exclude = s.ports.foreignPorts(64)
	}
	c.Exempt443 = httpproxy.CloudflareCIDRs()
	return c
}

func (s *server) configuredTunnelPortSafe() (port int) {
	defer func() {
		if recover() != nil {
			port = 0
		}
	}()
	if s.connectionSettings == nil {
		if s.cfg != nil {
			return s.cfg.Server.Port
		}
		return 0
	}
	return s.configuredTunnelPort()
}

func configHash(c shield.Config) string {
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// applyShield sends the current settings to the helper and, when the table
// was (re)created, re-sends the server's live blocks.
func (s *server) applyShield(ctx context.Context) error {
	l := s.l4
	l.mu.Lock()
	cfg := s.shieldConfig(l.settings)
	l.mu.Unlock()
	if err := cfg.Validate(); err != nil {
		return err
	}
	_, err := l.client.Do(ctx, shield.Request{Op: "apply", Config: &cfg})
	l.mu.Lock()
	if err != nil {
		l.lastErr = err.Error()
		l.appliedAs = ""
	} else {
		l.lastErr = ""
		l.appliedAs = configHash(cfg)
	}
	l.mu.Unlock()
	if err != nil {
		return err
	}
	if cfg.Enabled {
		now := time.Now()
		for ip, b := range s.listBlocks() {
			if ttl := int(b.Until.Sub(now).Seconds()); ttl > 0 {
				s.shieldQueue(banOp{ip: ip, ttl: ttl, ban: true})
			}
		}
	}
	s.l4.pubMu.Lock()
	s.l4.pubAt = time.Time{}
	s.l4.pubMu.Unlock()
	return nil
}

// shieldSyncLoop re-applies when the helper restarted, the port layout
// changed, or a previous apply failed.
func (s *server) shieldSyncLoop() {
	time.Sleep(3 * time.Second)
	for {
		if s.shutdown.Load() {
			return
		}
		l := s.l4
		l.mu.Lock()
		want := s.shieldConfig(l.settings)
		have := l.appliedAs
		l.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		resp, err := l.client.Do(ctx, shield.Request{Op: "status"})
		needs := err == nil && (have != configHash(want) || (want.Enabled && resp.Status != nil && !resp.Status.Applied))
		if needs {
			if err := s.applyShield(ctx); err != nil {
				log.Printf("[shield] apply failed: %v", err)
			} else {
				events().add(serverEvent{Kind: "shield", Message: fmt.Sprintf("L4 shield synced (enabled=%v, mode=%s)", want.Enabled, want.Mode)})
			}
		}
		cancel()
		time.Sleep(time.Minute)
	}
}

func (s *server) shieldQueue(op banOp) {
	if s.l4 == nil {
		return
	}
	select {
	case s.l4.banQ <- op:
	default: // queue full: the next sync re-sends every live block
	}
}

// shieldBanLoop batches kernel ban updates (one helper call per 500 ms).
func (s *server) shieldBanLoop() {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	var pending []banOp
	for {
		select {
		case op := <-s.l4.banQ:
			pending = append(pending, op)
			if len(pending) < shield.MaxBanBatch {
				continue
			}
		case <-t.C:
		}
		if len(pending) == 0 {
			continue
		}
		s.l4.mu.Lock()
		enabled := s.l4.settings.Enabled
		s.l4.mu.Unlock()
		if !enabled {
			pending = pending[:0]
			continue
		}
		byTTL := map[int][]string{}
		var unban []string
		for _, op := range pending {
			if op.ban {
				ttl := min(max(op.ttl, 60), 30*24*3600)
				byTTL[ttl] = append(byTTL[ttl], op.ip)
			} else {
				unban = append(unban, op.ip)
			}
		}
		pending = pending[:0]
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		for ttl, ips := range byTTL {
			for len(ips) > 0 {
				n := min(len(ips), shield.MaxBanBatch)
				if _, err := s.l4.client.Do(ctx, shield.Request{Op: "ban", IPs: ips[:n], TTL: ttl}); err != nil {
					s.logOnce("[shield] ban failed: "+err.Error(), "shield_ban", time.Minute)
				}
				ips = ips[n:]
			}
		}
		if len(unban) > 0 {
			_, _ = s.l4.client.Do(ctx, shield.Request{Op: "unban", IPs: unban})
		}
		cancel()
	}
}

// ---------------------------------------------------------------- feed

// validFeedURL allows https anywhere and http only to this machine.
func validFeedURL(raw string) bool {
	if raw == "" {
		return true
	}
	if len(raw) > 512 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Host == "" || u.Fragment != "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		return h == "127.0.0.1" || h == "::1" || h == "localhost"
	}
	return false
}

func (s *server) shieldFeedLoop() {
	time.Sleep(20 * time.Second)
	for {
		if s.shutdown.Load() {
			return
		}
		s.l4.mu.Lock()
		f, enabled := s.l4.settings.Feed, s.l4.settings.Enabled
		s.l4.mu.Unlock()
		if enabled && f.Enabled && f.URL != "" {
			n, err := s.fetchFeed(f)
			s.l4.mu.Lock()
			s.l4.feed.LastFetch = time.Now().Unix()
			if err != nil {
				s.l4.feed.Error = err.Error()
			} else {
				s.l4.feed.Error, s.l4.feed.LastOK, s.l4.feed.Entries = "", time.Now().Unix(), n
			}
			s.l4.mu.Unlock()
		}
		time.Sleep(feedInterval)
	}
}

func (s *server) fetchFeed(f feedSettings) (int, error) {
	if !validFeedURL(f.URL) {
		return 0, errors.New("invalid feed URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return 0, err
	}
	if f.Token != "" {
		req.Header.Set("Authorization", "Bearer "+f.Token)
	}
	req.Header.Set("User-Agent", "proxvn-shield-feed/1")
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("feed answered HTTP %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(io.LimitReader(resp.Body, feedMaxBody))
	sc.Buffer(make([]byte, 0, 4096), 4096)
	n := 0
	for sc.Scan() && n < feedMaxIPs {
		line := strings.TrimSpace(sc.Text())
		if i := strings.IndexAny(line, "# \t;"); i >= 0 {
			line = line[:i]
		}
		if line == "" {
			continue
		}
		p, err := shield.ParsePrefix(line)
		if err != nil || !feedAddressOK(p) {
			continue
		}
		s.shieldQueue(banOp{ip: p.String(), ttl: feedTTL, ban: true})
		n++
	}
	return n, sc.Err()
}

// feedAddressOK refuses entries that could lock out this host or its
// neighbours: private, loopback, link-local and very wide prefixes.
func feedAddressOK(p netip.Prefix) bool {
	a := p.Addr()
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() {
		return false
	}
	if a.Is4() {
		return p.Bits() >= 16
	}
	return p.Bits() >= 32
}

// ---------------------------------------------------------------- HTTP

// say picks the message in the language the Console asked for.
func say(c *gin.Context, vi, en string) string {
	l := strings.ToLower(c.GetHeader("X-Lang"))
	if l == "" {
		l = strings.ToLower(c.Query("lang"))
	}
	if l == "" {
		l = strings.ToLower(c.GetHeader("Accept-Language"))
	}
	if strings.HasPrefix(l, "vi") {
		return vi
	}
	return en
}

func maskSecret(v string) string {
	if v == "" {
		return ""
	}
	if len(v) <= 4 {
		return "••••"
	}
	return "••••" + v[len(v)-4:]
}

func (s *server) registerShieldAdmin(g *gin.RouterGroup) {
	g.GET("/shield", func(c *gin.Context) {
		l := s.l4
		l.mu.Lock()
		st := l.settings
		lastErr, feed := l.lastErr, l.feed
		l.mu.Unlock()
		st.Feed.Token = maskSecret(st.Feed.Token)
		cfg := s.shieldConfig(l.settings)
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		out := gin.H{"settings": st, "feed_status": feed, "last_error": lastErr,
			"ports": gin.H{"public_tcp": cfg.PublicTCP, "client_port": cfg.ClientPort, "udp": cfg.UDP, "exclude": cfg.Exclude}}
		if resp, err := l.client.Do(ctx, shield.Request{Op: "status"}); err == nil && resp.Status != nil {
			resp.Status.Config = nil
			out["status"] = resp.Status
			out["helper"] = true
		} else {
			out["helper"] = false
			out["helper_error"] = say(c, "Chưa kết nối được tiến trình lá chắn (proxvn-shield). Kiểm tra dịch vụ proxvn-shield trên máy chủ.", "The shield helper (proxvn-shield) is not reachable. Check the proxvn-shield service on the server.")
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": out})
	})
	g.PUT("/shield", func(c *gin.Context) {
		var body shieldSettings
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Dữ liệu không hợp lệ.", "Invalid request.")})
			return
		}
		l := s.l4
		l.mu.Lock()
		prev := l.settings
		l.mu.Unlock()
		if strings.HasPrefix(body.Feed.Token, "••••") {
			body.Feed.Token = prev.Feed.Token
		}
		body.Feed.URL = strings.TrimSpace(body.Feed.URL)
		body.Feed.Token = strings.TrimSpace(body.Feed.Token)
		if !validFeedURL(body.Feed.URL) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Địa chỉ nguồn danh sách chặn phải là https:// (http:// chỉ cho máy này).", "The blocklist feed must be an https:// URL (http:// only for this machine).")})
			return
		}
		if len(body.Feed.Token) > 256 || strings.ContainsAny(body.Feed.Token, "\r\n ") {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Token của nguồn danh sách chặn không hợp lệ.", "The feed token is invalid.")})
			return
		}
		if body.Feed.Enabled && body.Feed.URL == "" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Nhập địa chỉ nguồn trước khi bật.", "Enter the feed URL before enabling it.")})
			return
		}
		cfg := s.shieldConfig(body)
		if err := cfg.Validate(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Cấu hình không hợp lệ: ", "Invalid configuration: ") + err.Error()})
			return
		}
		body.Allow = cfg.Allow // normalised
		l.mu.Lock()
		l.settings = body
		l.mu.Unlock()
		ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Second)
		defer cancel()
		if err := s.applyShield(ctx); err != nil {
			l.mu.Lock()
			l.settings = prev
			l.mu.Unlock()
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": say(c, "Không áp dụng được: ", "Could not apply: ") + err.Error()})
			return
		}
		if s.db != nil {
			_ = s.db.SetSetting(shieldSettingsKey, body)
		}
		log.Printf("[admin] %s set L4 shield enabled=%v mode=%s", c.GetString("username"), body.Enabled, body.Mode)
		events().add(serverEvent{Kind: "shield", User: c.GetString("username"), Message: fmt.Sprintf("L4 shield %s, mode %s", map[bool]string{true: "on", false: "off"}[body.Enabled], body.Mode)})
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
	g.POST("/shield/feed/refresh", func(c *gin.Context) {
		l := s.l4
		l.mu.Lock()
		f, enabled := l.settings.Feed, l.settings.Enabled
		l.mu.Unlock()
		if !enabled || !f.Enabled || f.URL == "" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": say(c, "Bật lá chắn và nguồn danh sách chặn trước.", "Enable the shield and the feed first.")})
			return
		}
		n, err := s.fetchFeed(f)
		l.mu.Lock()
		l.feed.LastFetch = time.Now().Unix()
		if err != nil {
			l.feed.Error = err.Error()
		} else {
			l.feed.Error, l.feed.LastOK, l.feed.Entries = "", time.Now().Unix(), n
		}
		fs := l.feed
		l.mu.Unlock()
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": say(c, "Không tải được nguồn: ", "Feed fetch failed: ") + err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": fs})
	})
}

// publicShield is what the website shows: on/off, mode and a total. No
// thresholds, ports or addresses.
func (s *server) publicShield(c *gin.Context) {
	l := s.l4
	c.Header("Cache-Control", "public, max-age=30")
	if l == nil {
		c.JSON(http.StatusOK, gin.H{"enabled": false})
		return
	}
	l.pubMu.Lock()
	defer l.pubMu.Unlock()
	if l.pubBody != nil && time.Since(l.pubAt) < 30*time.Second {
		c.JSON(http.StatusOK, l.pubBody)
		return
	}
	l.mu.Lock()
	enabled, mode := l.settings.Enabled, l.settings.Mode
	l.mu.Unlock()
	out := gin.H{"enabled": false}
	if enabled {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		if resp, err := l.client.Do(ctx, shield.Request{Op: "status"}); err == nil && resp.Status != nil && resp.Status.Applied {
			var dropped uint64
			for _, v := range resp.Status.Counters {
				dropped += v.Packets
			}
			out = gin.H{"enabled": true, "mode": mode, "since": resp.Status.AppliedAt, "dropped": dropped}
		}
	}
	l.pubBody, l.pubAt = out, time.Now()
	c.JSON(http.StatusOK, out)
}
