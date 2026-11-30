package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"proxvn/backend/internal/api"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/middleware"
	"proxvn/backend/internal/tunnel"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// ---------------------------------------------------------------------------
// Site settings (ads, sponsor, analytics) — editable from the admin UI
// ---------------------------------------------------------------------------

type sponsorSettings struct {
	Active bool   `json:"active"`
	Label  string `json:"label"`
	Text   string `json:"text"`
	URL    string `json:"url"`
}

type announcementSettings struct {
	Active bool   `json:"active"`
	Text   string `json:"text"`
	URL    string `json:"url"`
	Level  string `json:"level"` // info | warn | success
}

type siteSettings struct {
	AdsEnabled         bool                 `json:"ads_enabled"`
	AdsenseClient      string               `json:"adsense_client"` // ca-pub-XXXXXXXX
	AdSlots            map[string]string    `json:"ad_slots"`       // placement -> data-ad-slot
	AdsTxt             string               `json:"ads_txt"`        // extra ads.txt lines
	AnalyticsID        string               `json:"analytics_id"`   // G-XXXXXXX
	GoogleVerification string               `json:"google_verification"`
	BingVerification   string               `json:"bing_verification"`
	Sponsor            sponsorSettings      `json:"sponsor"`
	Announcement       announcementSettings `json:"announcement"`
	// Service policy
	AllowRegistration    bool `json:"allow_registration"`
	MaxTunnelsPerUser    int  `json:"max_tunnels_per_user"`
	MaxSubdomainsPerUser int  `json:"max_subdomains_per_user"`
	SubdomainIdleDays    int  `json:"subdomain_idle_days"` // release unused reserved names after N days (0 = never)

	ContactEmail string `json:"contact_email"`
	AbuseEmail   string `json:"abuse_email"`
	DonateURL    string `json:"donate_url"`
}

func defaultSiteSettings() siteSettings {
	return siteSettings{
		AdSlots:              map[string]string{"home_mid": "", "docs_side": "", "docs_bottom": ""},
		Sponsor:              sponsorSettings{Label: "Tài trợ"},
		AllowRegistration:    true,
		MaxTunnelsPerUser:    10,
		MaxSubdomainsPerUser: 3,
		SubdomainIdleDays:    90,
	}
}

// serviceSettings returns the current settings (defaults before router init).
func serviceSettings() siteSettings {
	if siteStore == nil {
		return defaultSiteSettings()
	}
	return siteStore.get()
}

type siteSettingsStore struct {
	mu  sync.RWMutex
	cur siteSettings
	db  *database.Database
}

func newSiteSettingsStore(db *database.Database) *siteSettingsStore {
	st := &siteSettingsStore{cur: defaultSiteSettings(), db: db}
	if db != nil {
		var loaded siteSettings
		if ok, err := db.GetSetting("site", &loaded); ok && err == nil {
			if loaded.AdSlots == nil {
				loaded.AdSlots = map[string]string{}
			}
			st.cur = loaded
		}
	}
	return st
}

func (st *siteSettingsStore) get() siteSettings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	c := st.cur
	slots := make(map[string]string, len(c.AdSlots))
	for k, v := range c.AdSlots {
		slots[k] = v
	}
	c.AdSlots = slots
	return c
}

func (st *siteSettingsStore) set(v siteSettings) error {
	v.AdsenseClient = strings.TrimSpace(v.AdsenseClient)
	if v.AdsenseClient != "" && !strings.HasPrefix(v.AdsenseClient, "ca-pub-") && strings.HasPrefix(v.AdsenseClient, "pub-") {
		v.AdsenseClient = "ca-" + v.AdsenseClient
	}
	if v.AdSlots == nil {
		v.AdSlots = map[string]string{}
	}
	if st.db != nil {
		if err := st.db.SetSetting("site", v); err != nil {
			return err
		}
	}
	st.mu.Lock()
	st.cur = v
	st.mu.Unlock()
	siteGeneration.Add(1)
	return nil
}

// ---------------------------------------------------------------------------
// Bandwidth history for the admin charts (10s resolution, 6h window)
// ---------------------------------------------------------------------------

type histPoint struct {
	T       int64  `json:"t"`
	Up      uint64 `json:"up"`
	Down    uint64 `json:"down"`
	Tunnels int    `json:"tunnels"`
	Conns   int64  `json:"conns"`
}

type history struct {
	mu  sync.RWMutex
	pts []histPoint
	max int
}

func (h *history) add(p histPoint) {
	h.mu.Lock()
	h.pts = append(h.pts, p)
	if len(h.pts) > h.max {
		h.pts = h.pts[len(h.pts)-h.max:]
	}
	h.mu.Unlock()
}

func (h *history) all() []histPoint {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return append([]histPoint(nil), h.pts...)
}

// ---------------------------------------------------------------------------
// Router
// ---------------------------------------------------------------------------

var (
	siteStore *siteSettingsStore
	histStore = &history{max: 6 * 360}
)

func (s *server) siteDomain() string {
	if s.httpProxy != nil {
		return s.httpProxy.GetSiteDomain()
	}
	d := strings.Trim(s.cfg.Server.SiteDomain, ". ")
	if d == "" {
		d = strings.Trim(s.cfg.Server.HTTPDomain, ". ")
	}
	return d
}

func (s *server) tunnelHost() string {
	if h := strings.TrimSpace(os.Getenv("TUNNEL_HOST")); h != "" {
		return h
	}
	if d := s.siteDomain(); d != "" {
		return "tunnel." + d
	}
	return s.publicHost
}

func (s *server) buildRouter(cfg *config.Config, db *database.Database) http.Handler {
	siteStore = newSiteSettingsStore(db)
	s.loadBlocks()

	gin.SetMode(gin.ReleaseMode)
	gin.DisableConsoleColor()
	router := gin.New()
	router.TrustedPlatform = httpproxy.RealIPHeader
	_ = router.SetTrustedProxies(nil)
	router.RedirectTrailingSlash = false
	router.Use(middleware.RecoveryMiddleware())
	router.Use(apiLogger())
	router.Use(middleware.RequestSizeLimitMiddleware(10))
	router.Use(middleware.SecurityHeadersMiddleware())

	// Background samplers
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for range t.C {
			s.clientsMu.RLock()
			n := len(s.clients)
			s.clientsMu.RUnlock()
			histStore.add(histPoint{
				T: time.Now().Unix(), Up: atomic.LoadUint64(&s.totalBytesUp), Down: atomic.LoadUint64(&s.totalBytesDown),
				Tunnels: n, Conns: s.activeProxyConns(),
			})
			s.cleanupVisitors()
		}
	}()

	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "version": tunnel.Version, "uptime": int64(time.Since(s.runtimeStart).Seconds())})
	})

	// Prometheus metrics: loopback only (scrape locally or via SSH tunnel).
	router.GET("/metrics", func(c *gin.Context) {
		if !isLoopbackIP(c.ClientIP()) {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		c.String(http.StatusOK, s.prometheusMetrics())
	})

	pub := router.Group("/api/public")
	{
		pub.GET("/stats", func(c *gin.Context) {
			c.Header("Cache-Control", "public, max-age=15")
			byProto := s.tunnelsByProto()
			c.JSON(http.StatusOK, gin.H{
				"online": true, "version": tunnel.Version,
				"tunnels": byProto["http"] + byProto["tcp"] + byProto["udp"], "by_protocol": byProto,
				"uptime_seconds": int64(time.Since(s.runtimeStart).Seconds()),
				"server":         fmt.Sprintf("%s:%d", s.tunnelHost(), s.listenPort+1),
				"http_domain":    s.httpBaseDomain(),
			})
		})
		pub.GET("/site", func(c *gin.Context) {
			c.Header("Cache-Control", "public, max-age=60")
			st := siteStore.get()
			out := gin.H{"sponsor": st.Sponsor, "announcement": st.Announcement, "donate_url": st.DonateURL,
				"contact_email": st.ContactEmail, "abuse_email": st.AbuseEmail, "analytics_id": st.AnalyticsID,
				"allow_registration": st.AllowRegistration || strings.EqualFold(os.Getenv("ALLOW_REGISTRATION"), "true")}
			if st.AdsEnabled && st.AdsenseClient != "" {
				out["ads"] = gin.H{"client": st.AdsenseClient, "slots": st.AdSlots}
			}
			c.JSON(http.StatusOK, out)
		})
		// Lightweight info for CLI clients (sponsor line, latest version).
		pub.GET("/edge-info", func(c *gin.Context) {
			c.Header("Cache-Control", "public, max-age=300")
			st := siteStore.get()
			c.JSON(http.StatusOK, gin.H{"version": tunnel.Version, "sponsor": st.Sponsor,
				"nodes": []gin.H{{"id": "vn-1", "host": s.tunnelHost(), "port": s.listenPort + 1}}})
		})
	}

	// Legacy dashboard URLs → console
	router.GET("/dashboard/*any", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/console/") })

	if db != nil {
		authService := auth.NewAuthService(cfg.Auth.JWTSecret, cfg.Auth.TokenExpiry)
		handlers := api.NewHandler(db, authService)

		a := router.Group("/api")
		a.POST("/auth/login", middleware.RateLimitMiddleware(3, 5), middleware.BruteForceProtectionMiddleware(), handlers.Login)
		a.POST("/auth/register", middleware.RateLimitMiddleware(1, 3), func(c *gin.Context) {
			if !serviceSettings().AllowRegistration && !strings.EqualFold(os.Getenv("ALLOW_REGISTRATION"), "true") {
				c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Đăng ký tài khoản đang tắt"})
				return
			}
			handlers.Register(c)
		})

		protected := a.Group("")
		protected.Use(middleware.AuthMiddleware(authService))
		protected.GET("/profile", handlers.GetProfile)
		protected.PUT("/profile/password", middleware.RateLimitMiddleware(1, 5), handlers.ChangePassword)
		s.registerAccountRoutes(protected)

		adm := a.Group("/admin")
		adm.Use(middleware.AuthMiddleware(authService), middleware.AdminMiddleware())
		adm.GET("/users", handlers.GetAllUsers)
		adm.POST("/users", handlers.CreateUserByAdmin)
		adm.DELETE("/users/:id", handlers.DeleteUser)
		adm.GET("/db", handlers.GetSystemStats)
		s.registerAdminRoutes(adm)
	}

	static := newStaticSite(s)
	router.NoRoute(func(c *gin.Context) { static.ServeHTTP(c.Writer, c.Request) })
	return router
}

// startDashboardListener serves the router on the internal dashboard port.
func (s *server) startDashboardListener(h http.Handler) {
	bind := strings.TrimSpace(s.cfg.Server.DashboardBind)
	addr := net.JoinHostPort(bind, strconv.Itoa(s.listenPort))
	s.httpServer = &http.Server{
		Addr: addr,
		// This listener is not behind the trusted front door: strip the
		// internal real-IP header so it cannot be spoofed.
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Del(httpproxy.RealIPHeader)
			h.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	log.Printf("[http] Dashboard/API listening on %s (console: /console/)", addr)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("[http] dashboard listener error: %v", err)
	}
}

func apiLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		p := c.Request.URL.Path
		if !strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/api/public/") || strings.HasSuffix(p, "/ws") {
			return
		}
		log.Printf("[api] %s %s %d %s %s", c.Request.Method, p, c.Writer.Status(), time.Since(start).Round(time.Millisecond), c.ClientIP())
	}
}

// ---------------------------------------------------------------------------
// Admin API
// ---------------------------------------------------------------------------

type liveTunnel struct {
	ID            string `json:"id"`
	Owner         string `json:"owner,omitempty"`
	ownerID       string
	Protocol      string `json:"protocol"`
	Public        string `json:"public"`
	Subdomain     string `json:"subdomain,omitempty"`
	PublicPort    int    `json:"public_port,omitempty"`
	Target        string `json:"target"`
	RemoteIP      string `json:"remote_ip"`
	ClientVersion string `json:"client_version,omitempty"`
	ConnectedAt   int64  `json:"connected_at"`
	BytesUp       uint64 `json:"bytes_up"`
	BytesDown     uint64 `json:"bytes_down"`
	ActiveConns   int64  `json:"active_conns"`
	TotalConns    uint64 `json:"total_conns"`
	Requests      uint64 `json:"requests,omitempty"`
}

func (s *server) httpBaseDomain() string {
	if s.httpProxy != nil {
		return s.httpProxy.GetBaseDomain()
	}
	return ""
}

func (s *server) liveTunnels() []liveTunnel {
	base := s.httpBaseDomain()
	s.clientsMu.RLock()
	out := make([]liveTunnel, 0, len(s.clients))
	for _, c := range s.clients {
		t := liveTunnel{
			ID: c.clientID, Protocol: c.protocol, Target: c.target, RemoteIP: c.remoteIP,
			ClientVersion: c.clientVersion, ConnectedAt: c.connectedAt.Unix(), PublicPort: c.publicPort,
			Owner: c.username, ownerID: c.userID,
			BytesUp: atomic.LoadUint64(&c.bytesUp), BytesDown: atomic.LoadUint64(&c.bytesDown),
			ActiveConns: atomic.LoadInt64(&c.activeConnections), TotalConns: atomic.LoadUint64(&c.totalConnections),
		}
		if c.protocol == "http" && c.subdomain != "" {
			t.Subdomain = c.subdomain
			t.Public = fmt.Sprintf("https://%s.%s", c.subdomain, base)
			if s.httpProxy != nil {
				t.Requests = s.httpProxy.RequestCount(c.subdomain)
			}
		} else {
			t.Public = fmt.Sprintf("%s:%d", s.publicHost, c.publicPort)
		}
		out = append(out, t)
	}
	s.clientsMu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ConnectedAt > out[j].ConnectedAt })
	return out
}

func (s *server) tunnelsByProto() map[string]int {
	m := map[string]int{"http": 0, "tcp": 0, "udp": 0}
	s.clientsMu.RLock()
	for _, c := range s.clients {
		m[c.protocol]++
	}
	s.clientsMu.RUnlock()
	return m
}

func (s *server) activeProxyConns() int64 {
	var n int64
	s.clientsMu.RLock()
	for _, c := range s.clients {
		n += atomic.LoadInt64(&c.activeConnections)
	}
	s.clientsMu.RUnlock()
	return n
}

func (s *server) controlCertPin() string {
	certFile := filepath.Join(s.cfg.Server.DataDir, "server.crt")
	if s.cfg.TLS.CertFile != "" && s.cfg.TLS.CertFile != "./server.crt" {
		certFile = s.cfg.TLS.CertFile
	}
	return certPinFromFile(certFile)
}

func (s *server) overview() gin.H {
	s.udpMu.Lock()
	udpSessions := len(s.udpSessions)
	s.udpMu.Unlock()
	byProto := s.tunnelsByProto()
	return gin.H{
		"server": gin.H{
			"version": tunnel.Version, "started_at": s.runtimeStart.Unix(),
			"uptime_seconds": int64(time.Since(s.runtimeStart).Seconds()),
			"public_host":    s.publicHost, "tunnel_addr": fmt.Sprintf("%s:%d", s.tunnelHost(), s.listenPort+1),
			"http_domain": s.httpBaseDomain(), "site_domain": s.siteDomain(),
			"http_enabled": s.httpProxy != nil, "cert_pin": s.controlCertPin(),
			"max_tunnels_per_ip": s.maxTunnelsPerIP,
		},
		"system": s.sysStats.get(),
		"traffic": gin.H{
			"total_bytes_up": atomic.LoadUint64(&s.totalBytesUp), "total_bytes_down": atomic.LoadUint64(&s.totalBytesDown),
			"total_connections": atomic.LoadUint64(&s.totalConnections), "active_connections": s.activeProxyConns(),
			"udp_sessions": udpSessions,
		},
		"tunnels": gin.H{"total": byProto["http"] + byProto["tcp"] + byProto["udp"], "by_protocol": byProto},
		"ports":   s.ports.stats(),
		"blocked": len(s.listBlocks()),
	}
}

func (s *server) registerAdminRoutes(g *gin.RouterGroup) {
	g.GET("/overview", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true, "data": s.overview()}) })
	g.GET("/tunnels", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true, "data": s.liveTunnels()}) })
	g.GET("/history", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true, "data": histStore.all()}) })
	g.GET("/ports", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true, "data": s.ports.stats()}) })

	g.POST("/tunnels/:id/kick", func(c *gin.Context) {
		var body struct {
			BlockMinutes int    `json:"block_minutes"`
			Reason       string `json:"reason"`
		}
		_ = c.ShouldBindJSON(&body)
		sess, ok := s.kickClient(c.Param("id"))
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Tunnel không tồn tại"})
			return
		}
		if body.BlockMinutes > 0 {
			s.blockIP(sess.remoteIP, time.Duration(body.BlockMinutes)*time.Minute, strings.TrimSpace(body.Reason))
		}
		log.Printf("[admin] %s kicked tunnel %s (%s), block=%dm", c.GetString("username"), sess.clientID, sess.remoteIP, body.BlockMinutes)
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	g.GET("/subdomains", func(c *gin.Context) {
		claims, err := s.db.ListSubdomainClaims("")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": claims})
	})
	g.DELETE("/subdomains/:sub", func(c *gin.Context) {
		if err := s.db.ReleaseSubdomain("", c.Param("sub")); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Không tìm thấy"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
	g.POST("/users/:id/role", func(c *gin.Context) {
		var body struct {
			Role string `json:"role"`
		}
		_ = c.ShouldBindJSON(&body)
		if body.Role != "admin" && body.Role != "user" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "role phải là admin hoặc user"})
			return
		}
		if database.NormID(c.Param("id")) == database.NormID(c.GetString("user_id")) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Không thể tự đổi quyền của chính mình"})
			return
		}
		if err := s.db.SetUserRole(c.Param("id"), body.Role); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
	g.POST("/users/:id/api-key", func(c *gin.Context) {
		key, err := s.db.RegenerateAPIKey(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"api_key": key}})
	})

	g.GET("/blocks", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true, "data": s.listBlocks()}) })
	g.POST("/blocks", func(c *gin.Context) {
		var body struct {
			IP      string `json:"ip"`
			Minutes int    `json:"minutes"`
			Reason  string `json:"reason"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || net.ParseIP(strings.TrimSpace(body.IP)) == nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "IP không hợp lệ"})
			return
		}
		if body.Minutes <= 0 {
			body.Minutes = 60 * 24
		}
		ip := strings.TrimSpace(body.IP)
		s.blockIP(ip, time.Duration(body.Minutes)*time.Minute, body.Reason)
		// Disconnect existing tunnels from this IP.
		for _, t := range s.liveTunnels() {
			if t.RemoteIP == ip {
				s.kickClient(t.ID)
			}
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
	g.DELETE("/blocks/:ip", func(c *gin.Context) {
		s.unblockIP(c.Param("ip"))
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	g.GET("/site-settings", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true, "data": siteStore.get()}) })
	g.PUT("/site-settings", func(c *gin.Context) {
		var v siteSettings
		if err := c.ShouldBindJSON(&v); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Dữ liệu không hợp lệ"})
			return
		}
		if err := siteStore.set(v); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}
		log.Printf("[admin] %s updated site settings", c.GetString("username"))
		c.JSON(http.StatusOK, gin.H{"success": true, "data": siteStore.get()})
	})

	upgrader := websocket.Upgrader{
		ReadBufferSize: 1024, WriteBufferSize: 8192,
		CheckOrigin: func(r *http.Request) bool {
			o := r.Header.Get("Origin")
			if o == "" {
				return true
			}
			host := strings.TrimPrefix(strings.TrimPrefix(o, "https://"), "http://")
			return host == r.Host
		},
	}
	g.GET("/ws", func(c *gin.Context) {
		conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		conn.SetReadLimit(1024)
		// Reader goroutine detects client close.
		closed := make(chan struct{})
		go func() {
			defer close(closed)
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()
		send := func() error {
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			return conn.WriteJSON(gin.H{"type": "snapshot", "overview": s.overview(), "tunnels": s.liveTunnels(), "t": time.Now().Unix()})
		}
		if send() != nil {
			return
		}
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if send() != nil {
					return
				}
			case <-closed:
				return
			}
		}
	})
}

func (s *server) prometheusMetrics() string {
	var b strings.Builder
	by := s.tunnelsByProto()
	sys := s.sysStats.get()
	w := func(name, typ, help string, v any) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n%s %v\n", name, help, name, typ, name, v)
	}
	w("proxvn_active_tunnels", "gauge", "Active tunnels", by["http"]+by["tcp"]+by["udp"])
	for _, p := range []string{"http", "tcp", "udp"} {
		fmt.Fprintf(&b, "proxvn_active_tunnels_by_protocol{protocol=%q} %d\n", p, by[p])
	}
	w("proxvn_active_connections", "gauge", "Active proxied connections", s.activeProxyConns())
	w("proxvn_connections_total", "counter", "Total proxied connections", atomic.LoadUint64(&s.totalConnections))
	w("proxvn_bytes_up_total", "counter", "Bytes client->visitor", atomic.LoadUint64(&s.totalBytesUp))
	w("proxvn_bytes_down_total", "counter", "Bytes visitor->client", atomic.LoadUint64(&s.totalBytesDown))
	w("proxvn_process_rss_bytes", "gauge", "Resident memory", sys.ProcRSS)
	w("proxvn_goroutines", "gauge", "Goroutines", sys.Goroutines)
	w("proxvn_open_fds", "gauge", "Open file descriptors", sys.OpenFDs)
	st := s.ports.stats()
	w("proxvn_ports_available", "gauge", "Free public ports", st.Available)
	return b.String()
}
