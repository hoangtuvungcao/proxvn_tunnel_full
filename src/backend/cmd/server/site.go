package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"proxvn/backend/internal/api"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/mailer"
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
	AllowRegistration        bool            `json:"allow_registration"`
	RequireEmailVerification bool            `json:"require_email_verification"`
	SecurityAlerts           map[string]bool `json:"security_alerts"`
	MaxTunnelsPerUser        int             `json:"max_tunnels_per_user"`
	MaxSubdomainsPerUser     int             `json:"max_subdomains_per_user"`
	SubdomainIdleDays        int             `json:"subdomain_idle_days"` // release unused reserved names after N days (0 = never)

	ContactEmail string `json:"contact_email"`
	AbuseEmail   string `json:"abuse_email"`
	DonateURL    string `json:"donate_url"`
	IndexNowKey  string `json:"indexnow_key"`
	IndexNowLast string `json:"indexnow_last"` // fingerprint of the last submitted URL set
}

func defaultSiteSettings() siteSettings {
	return siteSettings{
		AdSlots:              map[string]string{"home_mid": "", "docs_side": "", "docs_bottom": ""},
		Sponsor:              sponsorSettings{Label: "Tài trợ"},
		AllowRegistration:    true,
		SecurityAlerts:       map[string]bool{"new_login": true, "password_changed": true, "api_key": true},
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
		loaded := defaultSiteSettings()
		if ok, err := db.GetSetting("site", &loaded); ok && err == nil {
			if loaded.AdSlots == nil {
				loaded.AdSlots = map[string]string{}
			}
			if loaded.SecurityAlerts == nil {
				loaded.SecurityAlerts = defaultSiteSettings().SecurityAlerts
			}
			st.cur = loaded
		}
	}
	return st
}

func (st *siteSettingsStore) get() siteSettings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return copySiteSettings(st.cur)
}

func copySiteSettings(c siteSettings) siteSettings {
	slots := make(map[string]string, len(c.AdSlots))
	for k, v := range c.AdSlots {
		slots[k] = v
	}
	c.AdSlots = slots
	alerts := make(map[string]bool, len(c.SecurityAlerts))
	for kind, enabled := range c.SecurityAlerts {
		alerts[kind] = enabled
	}
	c.SecurityAlerts = alerts
	return c
}

func (st *siteSettingsStore) set(v siteSettings) error {
	return st.update(func(current *siteSettings) error {
		*current = v
		return nil
	})
}

// update keeps partial admin edits and IndexNow bookkeeping in one transaction
// so a concurrent background update cannot restore an older configuration.
func (st *siteSettingsStore) update(edit func(*siteSettings) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	v := copySiteSettings(st.cur)
	if err := edit(&v); err != nil {
		return err
	}
	// Own the caller's map before normalization, including failed validation.
	slots := make(map[string]string, len(v.AdSlots))
	for k, id := range v.AdSlots {
		slots[k] = id
	}
	v.AdSlots = slots
	alerts := make(map[string]bool, len(v.SecurityAlerts))
	if v.SecurityAlerts == nil {
		v.SecurityAlerts = defaultSiteSettings().SecurityAlerts
	}
	for kind, enabled := range v.SecurityAlerts {
		switch kind {
		case mailer.AlertNewLogin, mailer.AlertPasswordChg, mailer.AlertAPIKey, mailer.AlertEmailChange, mailer.AlertPasswordReset:
			alerts[kind] = enabled
		default:
			return invalidSiteSetting("Loại cảnh báo bảo mật không hợp lệ")
		}
	}
	v.SecurityAlerts = alerts
	if err := validateSiteSettings(&v); err != nil {
		return err
	}
	if st.db != nil {
		if err := st.db.SetSetting("site", v); err != nil {
			return err
		}
	}
	st.cur = v
	siteGeneration.Add(1)
	return nil
}

var (
	adsenseClientRE = regexp.MustCompile(`^ca-pub-[0-9]{16}$`)
	adSlotRE        = regexp.MustCompile(`^[0-9]{1,20}$`)
	analyticsIDRE   = regexp.MustCompile(`^G-[A-Z0-9]{4,32}$`)
	indexNowKeyRE   = regexp.MustCompile(`^[A-Za-z0-9-]{8,128}$`)
	adsDomainRE     = regexp.MustCompile(`(?i)^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)
)

type siteSettingsValidationError struct{ message string }

func (e *siteSettingsValidationError) Error() string { return e.message }

func invalidSiteSetting(message string) error {
	return &siteSettingsValidationError{message: message}
}

func validateSiteSettings(v *siteSettings) error {
	v.AdsenseClient = strings.TrimSpace(v.AdsenseClient)
	if strings.HasPrefix(v.AdsenseClient, "pub-") {
		v.AdsenseClient = "ca-" + v.AdsenseClient
	}
	if v.AdsenseClient != "" && !adsenseClientRE.MatchString(v.AdsenseClient) {
		return invalidSiteSetting("AdSense client phải có dạng ca-pub- và đúng 16 chữ số")
	}
	if v.AdsEnabled && v.AdsenseClient == "" {
		return invalidSiteSetting("Cần nhập AdSense client hợp lệ trước khi bật quảng cáo")
	}
	if v.AdSlots == nil {
		v.AdSlots = map[string]string{}
	}
	for placement, id := range v.AdSlots {
		switch placement {
		case "home_mid", "docs_side", "docs_bottom":
		default:
			return invalidSiteSetting("Vị trí quảng cáo không được hỗ trợ: " + placement)
		}
		id = strings.TrimSpace(id)
		if id != "" && !adSlotRE.MatchString(id) {
			return invalidSiteSetting("Ad slot phải chỉ gồm 1–20 chữ số")
		}
		v.AdSlots[placement] = id
	}
	v.AnalyticsID = strings.ToUpper(strings.TrimSpace(v.AnalyticsID))
	if v.AnalyticsID != "" && !analyticsIDRE.MatchString(v.AnalyticsID) {
		return invalidSiteSetting("Google Analytics ID phải có dạng G-XXXXXXXXXX")
	}
	for _, item := range []struct {
		name string
		p    *string
	}{{"Google verification", &v.GoogleVerification}, {"Bing verification", &v.BingVerification}} {
		*item.p = strings.TrimSpace(*item.p)
		if len(*item.p) > 512 || strings.ContainsAny(*item.p, `<>"'&`) || strings.IndexFunc(*item.p, unicode.IsSpace) >= 0 || strings.IndexFunc(*item.p, unicode.IsControl) >= 0 {
			return invalidSiteSetting(item.name + " phải là mã xác minh, không phải thẻ HTML")
		}
	}
	for _, item := range []struct {
		name string
		p    *string
	}{{"Sponsor URL", &v.Sponsor.URL}, {"Announcement URL", &v.Announcement.URL}, {"Donate URL", &v.DonateURL}} {
		*item.p = strings.TrimSpace(*item.p)
		if *item.p == "" {
			continue
		}
		u, err := url.Parse(*item.p)
		if err != nil || len(*item.p) > 2048 || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || strings.IndexFunc(*item.p, unicode.IsControl) >= 0 || strings.IndexFunc(*item.p, unicode.IsSpace) >= 0 {
			return invalidSiteSetting(item.name + " phải là URL http:// hoặc https:// hợp lệ, không chứa tài khoản/mật khẩu")
		}
	}
	for _, item := range []struct {
		name string
		p    *string
	}{{"Contact email", &v.ContactEmail}, {"Abuse email", &v.AbuseEmail}} {
		*item.p = strings.TrimSpace(*item.p)
		if *item.p == "" {
			continue
		}
		addr, err := mail.ParseAddress(*item.p)
		if err != nil || len(*item.p) > 254 || addr.Address != *item.p || strings.IndexFunc(*item.p, unicode.IsControl) >= 0 {
			return invalidSiteSetting(item.name + " phải là một địa chỉ email hợp lệ")
		}
	}
	v.Sponsor.Label = strings.TrimSpace(v.Sponsor.Label)
	v.Sponsor.Text = strings.TrimSpace(v.Sponsor.Text)
	v.Announcement.Text = strings.TrimSpace(v.Announcement.Text)
	v.Announcement.Level = strings.TrimSpace(v.Announcement.Level)
	if len(v.Sponsor.Label) > 100 || len(v.Sponsor.Text) > 1000 || len(v.Announcement.Text) > 2000 {
		return invalidSiteSetting("Nội dung tài trợ/thông báo vượt quá độ dài cho phép")
	}
	if v.Sponsor.Active && (v.Sponsor.Text == "" || v.Sponsor.URL == "") {
		return invalidSiteSetting("Tài trợ đang bật cần có nội dung và URL")
	}
	if v.Announcement.Active && v.Announcement.Text == "" {
		return invalidSiteSetting("Thông báo đang bật cần có nội dung")
	}
	switch v.Announcement.Level {
	case "":
		v.Announcement.Level = "info"
	case "info", "warn", "success":
	default:
		return invalidSiteSetting("Mức thông báo phải là info, warn hoặc success")
	}
	if v.MaxTunnelsPerUser < 1 || v.MaxTunnelsPerUser > 10000 || v.MaxSubdomainsPerUser < 0 || v.MaxSubdomainsPerUser > 10000 || v.SubdomainIdleDays < 0 || v.SubdomainIdleDays > 3650 {
		return invalidSiteSetting("Giới hạn tunnel phải từ 1–10000, subdomain từ 0–10000, số ngày hết hạn từ 0–3650")
	}
	v.AdsTxt = strings.TrimSpace(strings.ReplaceAll(v.AdsTxt, "\r\n", "\n"))
	if len(v.AdsTxt) > 32768 || strings.ContainsRune(v.AdsTxt, '\r') || strings.IndexFunc(v.AdsTxt, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0 {
		return invalidSiteSetting("ads.txt tối đa 32 KiB và không được chứa ký tự điều khiển")
	}
	if err := validateAdsTxt(v.AdsTxt); err != nil {
		return err
	}
	if v.IndexNowKey != "" && !indexNowKeyRE.MatchString(v.IndexNowKey) {
		return invalidSiteSetting("IndexNow key phải có 8–128 ký tự chữ, số hoặc dấu gạch ngang")
	}
	return nil
}

func validateAdsTxt(text string) error {
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.SplitN(raw, "#", 2)[0])
		if line == "" {
			continue
		}
		invalid := func() error {
			return invalidSiteSetting(fmt.Sprintf("ads.txt dòng %d: cần domain, publisher ID, DIRECT hoặc RESELLER [, certification ID]", i+1))
		}
		if strings.ContainsAny(line, `<>"'`) {
			return invalid()
		}
		if key, value, ok := strings.Cut(line, "="); ok && !strings.Contains(line, ",") {
			switch strings.ToUpper(strings.TrimSpace(key)) {
			case "CONTACT", "OWNERDOMAIN", "MANAGERDOMAIN", "SUBDOMAIN", "INVENTORYPARTNERDOMAIN":
				if strings.TrimSpace(value) == "" || len(value) > 2048 {
					return invalid()
				}
				continue
			default:
				return invalid()
			}
		}
		fields := strings.Split(line, ",")
		if len(fields) < 3 || len(fields) > 4 {
			return invalid()
		}
		for j := range fields {
			fields[j] = strings.TrimSpace(fields[j])
			if fields[j] == "" || len(fields[j]) > 256 || strings.IndexFunc(fields[j], unicode.IsSpace) >= 0 {
				return invalid()
			}
		}
		if !adsDomainRE.MatchString(fields[0]) || (!strings.EqualFold(fields[2], "DIRECT") && !strings.EqualFold(fields[2], "RESELLER")) {
			return invalid()
		}
	}
	return nil
}

type readinessCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type siteReadinessReport struct {
	PublicPages   int              `json:"public_pages"`
	CanonicalBase string           `json:"canonical_base"`
	AdPlacements  int              `json:"ad_placements"`
	Checks        []readinessCheck `json:"checks"`
}

// siteReadiness reports local configuration, never external approval or income.
func (s *server) siteReadiness() siteReadinessReport {
	st := serviceSettings()
	report := siteReadinessReport{Checks: []readinessCheck{}}
	add := func(id, status, message string) {
		report.Checks = append(report.Checks, readinessCheck{id, status, message})
	}
	domain := s.siteDomain()
	if domain != "" {
		report.CanonicalBase = "https://" + domain
	}
	if !publicSEODomain(domain) {
		add("canonical_domain", "warn", "Cần cấu hình SITE_DOMAIN công khai và HTTPS trước khi gửi sitemap/xét duyệt quảng cáo")
	} else {
		add("canonical_domain", "pass", "Đã cấu hình domain canonical; cần kiểm tra DNS và chứng chỉ trên môi trường triển khai")
	}
	pages := map[string]bool{}
	if s.static != nil {
		for _, pg := range s.static.sitemapPages() {
			pages[pg.loc] = true
		}
	}
	report.PublicPages = len(pages)
	if report.PublicPages > 0 {
		add("sitemap", "pass", fmt.Sprintf("Sitemap có %d trang công khai, không gồm console và trang 404", report.PublicPages))
	} else {
		add("sitemap", "fail", "Không tìm thấy trang HTML công khai; kiểm tra FRONTEND_DIR và bản build website")
	}
	if !adsenseClientRE.MatchString(st.AdsenseClient) {
		add("adsense_account", "warn", "Chưa có AdSense client hợp lệ (ca-pub- và 16 chữ số)")
	} else if !st.AdsEnabled {
		add("adsense_account", "warn", "Đã cấu hình tài khoản AdSense nhưng quảng cáo đang tắt")
	} else {
		add("adsense_account", "pass", "Đã bật cấu hình AdSense; trạng thái này không xác nhận Google đã duyệt website")
	}
	for _, name := range []string{"home_mid", "docs_bottom"} {
		if adSlotRE.MatchString(st.AdSlots[name]) {
			report.AdPlacements++
		}
	}
	if report.AdPlacements == 0 {
		add("ad_slots", "warn", "Chưa cấu hình ad slot cho trang chủ hoặc cuối bài viết; website không tự tạo slot quảng cáo")
	} else {
		add("ad_slots", "pass", fmt.Sprintf("Đã cấu hình %d vị trí quảng cáo đang được giao diện sử dụng", report.AdPlacements))
	}
	if err := validateAdsTxt(st.AdsTxt); err != nil {
		add("ads_txt", "fail", "Dòng ads.txt bổ sung không hợp lệ; hãy sửa cấu hình trước khi gửi xét duyệt")
	} else if adsenseClientRE.MatchString(st.AdsenseClient) {
		add("ads_txt", "pass", "ads.txt tự xuất publisher ID của tài khoản AdSense và loại bỏ dòng trùng; cần kiểm tra Google đã crawl")
	} else {
		add("ads_txt", "warn", "Chưa có publisher ID để tự tạo dòng Google trong ads.txt")
	}
	if pages["/privacy"] && pages["/terms"] && pages["/about"] {
		add("policy_pages", "pass", "Có trang quyền riêng tư, điều khoản và giới thiệu; cần rà soát nội dung theo hoạt động thực tế")
	} else {
		add("policy_pages", "fail", "Thiếu trang quyền riêng tư, điều khoản hoặc giới thiệu công khai")
	}
	if st.ContactEmail != "" && st.AbuseEmail != "" {
		add("contact", "pass", "Đã cấu hình email liên hệ và báo cáo lạm dụng")
	} else {
		add("contact", "warn", "Cần cấu hình email liên hệ và báo cáo lạm dụng có người theo dõi")
	}
	add("consent_requirements", "warn", "Cần được AdSense chấp thuận và cấu hình Google-certified CMP phù hợp cho EEA/UK/Thụy Sĩ; kiểm tra này không xác nhận tuân thủ hay doanh thu")
	return report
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
	if s.connectionSettings != nil {
		return s.connectionConfig().TunnelHost
	}
	if h := strings.TrimSpace(os.Getenv("TUNNEL_HOST")); h != "" {
		return h
	}
	if d := s.siteDomain(); d != "" {
		return "tunnel." + d
	}
	return s.publicHost
}

// healthDetailsAllowed only permits direct local monitoring. A loopback TCP
// peer can also be a reverse proxy, so any visitor/forwarding metadata makes
// the request public even when that metadata itself names a loopback address.
func healthDetailsAllowed(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !isLoopbackIP(host) {
		return false
	}
	for name := range r.Header {
		name = strings.ToLower(name)
		if strings.HasPrefix(name, "x-forwarded-") || name == "forwarded" ||
			name == strings.ToLower(httpproxy.RealIPHeader) || name == "x-real-ip" ||
			name == "cf-connecting-ip" || name == "cf-visitor" {
			return false
		}
	}
	return true
}

func (s *server) serveHealth(c *gin.Context) {
	// Never allow a cached local response to expose monitoring data publicly.
	c.Header("Cache-Control", "no-store")
	out := gin.H{"status": "ok"}
	statusCode := http.StatusOK
	if s.shutdown.Load() || !s.updateReadiness.ready() {
		out["status"] = "starting"
		statusCode = http.StatusServiceUnavailable
	}
	if healthDetailsAllowed(c.Request) {
		out["version"] = tunnel.Version
		out["uptime"] = int64(time.Since(s.runtimeStart).Seconds())
	}
	c.JSON(statusCode, out)
}

func (s *server) registerPublicSiteRoutes(router *gin.Engine) *gin.RouterGroup {
	pub := router.Group("/api/public")
	s.registerPublicConnectionRoutes(pub)
	pub.GET("/stats", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=15")
		c.JSON(http.StatusOK, gin.H{"online": true})
	})
	pub.GET("/shield", s.publicShield)
	pub.GET("/site", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=60")
		c.JSON(http.StatusOK, publicSiteConfig(serviceSettings()))
	})
	// Connection discovery is intentionally public for CLI clients; it does not
	// include live traffic, account data, or administrator configuration.
	pub.GET("/edge-info", func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=300")
		st := serviceSettings()
		c.JSON(http.StatusOK, gin.H{"version": tunnel.Version, "sponsor": st.Sponsor,
			"nodes": []gin.H{{"id": "primary", "host": s.tunnelHost(), "port": s.configuredTunnelPort()}}})
	})
	return pub
}

// publicSiteConfig is shared by the public API and initial HTML. Keep this an
// explicit projection: private security/mail/IndexNow settings never belong in it.
func publicSiteConfig(st siteSettings) gin.H {
	out := gin.H{"sponsor": st.Sponsor, "announcement": st.Announcement, "donate_url": st.DonateURL,
		"contact_email": st.ContactEmail, "abuse_email": st.AbuseEmail, "analytics_id": st.AnalyticsID,
		"allow_registration": st.AllowRegistration || strings.EqualFold(os.Getenv("ALLOW_REGISTRATION"), "true"),
		"limits": gin.H{"tunnels_per_account": st.MaxTunnelsPerUser,
			"reserved_names_per_account": st.MaxSubdomainsPerUser, "reserved_name_idle_days": st.SubdomainIdleDays}}
	if st.AdsEnabled && adsenseClientRE.MatchString(st.AdsenseClient) {
		slots := make(map[string]string)
		for name, id := range st.AdSlots {
			if adSlotRE.MatchString(id) {
				slots[name] = id
			}
		}
		out["ads"] = gin.H{"client": st.AdsenseClient, "slots": slots}
	}
	return out
}

func (s *server) buildRouter(cfg *config.Config, db *database.Database) http.Handler {
	s.db = db
	siteStore = newSiteSettingsStore(db)
	s.initConnectionSettings(db)
	s.loadBlocks()
	s.startShield()
	s.startLink()

	gin.SetMode(gin.ReleaseMode)
	gin.DisableConsoleColor()
	router := gin.New()
	router.TrustedPlatform = httpproxy.RealIPHeader
	_ = router.SetTrustedProxies(nil)
	router.RedirectTrailingSlash = false
	router.Use(middleware.RecoveryMiddleware())
	router.Use(middleware.SecurityHeadersMiddleware())
	router.Use(apiProtectionMiddleware()...)
	router.Use(apiLogger())
	router.Use(middleware.RequestSizeLimitMiddleware(10))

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

	router.GET("/health", s.serveHealth)

	// Prometheus metrics: loopback only (scrape locally or via SSH tunnel).
	router.GET("/metrics", func(c *gin.Context) {
		if !isLoopbackIP(c.ClientIP()) {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		c.String(http.StatusOK, s.prometheusMetrics())
	})

	pub := s.registerPublicSiteRoutes(router)
	s.registerLinkRoutes(router)

	// Legacy dashboard URLs → console
	router.GET("/dashboard/*any", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/console/") })

	if db != nil {
		authService := auth.NewAuthService(cfg.Auth.JWTSecret, cfg.Auth.TokenExpiry)
		handlers := api.NewHandler(db, authService)
		s.mail = newAccountMail(s, cfg, db)
		handlers.Hooks = s.mail.hooks()

		captcha := newCaptchaGate(cfg.Auth.JWTSecret)
		a := router.Group("/api")
		s.mail.registerPublic(a)
		s.mail.registerUnsubscribe(pub)
		a.GET("/auth/captcha", middleware.RateLimitMiddleware(10, 20), captcha.handleIssue)
		a.POST("/auth/login", middleware.RateLimitMiddleware(3, 5), middleware.BruteForceProtectionMiddleware(), captcha.middleware(), handlers.Login)
		a.POST("/auth/login/2fa", middleware.RateLimitMiddleware(3, 5), middleware.BruteForceProtectionMiddleware(), handlers.Verify2FALogin)
		a.POST("/auth/register", middleware.RateLimitMiddleware(1, 3), func(c *gin.Context) {
			if !serviceSettings().AllowRegistration && !strings.EqualFold(os.Getenv("ALLOW_REGISTRATION"), "true") {
				c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Đăng ký tài khoản đang tắt"})
				return
			}
			c.Next()
		}, captcha.middleware(), handlers.Register)

		protected := a.Group("")
		protected.Use(middleware.AuthMiddleware(authService, db), s.enforceEmailVerification())
		protected.GET("/profile", handlers.GetProfile)
		protected.PUT("/profile/password", middleware.RateLimitMiddleware(1, 5), handlers.ChangePassword)
		s.registerProfileRoutes(protected)
		s.register2FARoutes(protected, authService)
		s.mail.registerProtected(protected)
		s.registerAccountRoutes(protected)

		adm := a.Group("/admin")
		adm.Use(middleware.AuthMiddleware(authService, db), middleware.AdminMiddleware())
		s.registerAdminConnectionRoutes(adm)
		s.registerAdminBlogRoutes(adm)
		adm.GET("/users", handlers.GetAllUsers)
		adm.POST("/users", handlers.CreateUserByAdmin)
		adm.DELETE("/users/:id", handlers.DeleteUser)
		adm.GET("/db", handlers.GetSystemStats)
		s.registerAdminRoutes(adm)
		s.mail.registerAdmin(adm)
	}

	static := newStaticSite(s)
	static.initializeBlog()
	// gin pre-sets 404 for NoRoute; reset it so handlers that don't call
	// WriteHeader explicitly (robots.txt, sitemap.xml, ads.txt…) return 200.
	router.NoRoute(func(c *gin.Context) {
		c.Status(http.StatusOK)
		static.ServeHTTP(c.Writer, c.Request)
	})
	s.static = static
	go s.autoIndexNow()
	return router
}

// startDashboardListener serves the router on the internal dashboard port.
func (s *server) startDashboardListener(h http.Handler) {
	bind := strings.TrimSpace(s.cfg.Server.DashboardBind)
	addr := net.JoinHostPort(bind, strconv.Itoa(s.listenPort))
	httpServer := &http.Server{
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
	s.lifecycleMu.Lock()
	if s.shutdown.Load() {
		s.lifecycleMu.Unlock()
		return
	}
	s.httpServer = httpServer
	s.lifecycleMu.Unlock()
	log.Printf("[http] Dashboard/API listening on %s (console: /console/)", addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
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
	Via           string `json:"via,omitempty"`        // "ssh" for the SSH gateway
	Anonymous     bool   `json:"anonymous,omitempty"`  // no API key
	ExpiresAt     int64  `json:"expires_at,omitempty"` // hard lifetime (anonymous SSH)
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
			Via: c.via, Anonymous: c.userID == "",
		}
		if !c.expiresAt.IsZero() {
			t.ExpiresAt = c.expiresAt.Unix()
		}
		if c.protocol == "tls" && c.subdomain != "" {
			t.Subdomain = c.subdomain
			t.Public = fmt.Sprintf("tls://%s.%s", c.subdomain, base)
		} else if c.protocol == "http" && c.subdomain != "" {
			t.Subdomain = c.subdomain
			t.Public = fmt.Sprintf("https://%s.%s", c.subdomain, base)
			if s.httpProxy != nil {
				t.Requests = s.httpProxy.RequestCount(c.subdomain)
			}
		} else {
			t.Public = net.JoinHostPort(s.advertisedPublicHost(), strconv.Itoa(c.publicPort))
		}
		out = append(out, t)
	}
	s.clientsMu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ConnectedAt > out[j].ConnectedAt })
	return out
}

func (s *server) tunnelsByProto() map[string]int {
	m := map[string]int{"http": 0, "tcp": 0, "udp": 0, "tls": 0}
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
			"public_host":    s.advertisedPublicHost(), "tunnel_addr": s.configuredTunnelAddress(),
			"http_domain": s.httpBaseDomain(), "site_domain": s.siteDomain(),
			"http_enabled": s.httpProxy != nil, "cert_pin": s.configuredCurrentCertPin(),
			"max_tunnels_per_ip": s.maxTunnelsPerIP,
		},
		"system": s.sysStats.get(),
		"traffic": gin.H{
			"total_bytes_up": atomic.LoadUint64(&s.totalBytesUp), "total_bytes_down": atomic.LoadUint64(&s.totalBytesDown),
			"total_connections": atomic.LoadUint64(&s.totalConnections), "active_connections": s.activeProxyConns(),
			"udp_sessions": udpSessions,
		},
		"tunnels": gin.H{"total": byProto["http"] + byProto["tcp"] + byProto["udp"] + byProto["tls"], "by_protocol": byProto},
		"ports":   s.ports.stats(),
		"blocked": len(s.listBlocks()),
		"ssh":     s.sshOverview(),
	}
}

func parsePagination(c *gin.Context, defaultLimit int) (active bool, page, limit, offset int) {
	if c.Query("page") == "" && c.Query("limit") == "" {
		return false, 1, defaultLimit, 0
	}
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil || page < 1 {
		page = 1
	}
	limit, err = strconv.Atoi(c.Query("limit"))
	if err != nil || limit < 1 {
		limit = defaultLimit
	}
	if limit > 100 {
		limit = 100
	}
	return true, page, limit, (page - 1) * limit
}

func paginatedResult(items any, total, page, limit int) gin.H {
	totalPages := (total + limit - 1) / limit
	if totalPages < 1 {
		totalPages = 1
	}
	return gin.H{"items": items, "total": total, "page": page, "limit": limit, "total_pages": totalPages}
}

func (s *server) registerAdminRoutes(g *gin.RouterGroup) {
	s.registerShieldAdmin(g)
	s.registerLinkAdmin(g)
	g.GET("/overview", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true, "data": s.overview()}) })
	g.GET("/tunnels", func(c *gin.Context) {
		list := s.liveTunnels()
		if ok, page, limit, offset := parsePagination(c, 50); ok {
			q := strings.ToLower(strings.TrimSpace(c.Query("q")))
			proto := strings.ToLower(strings.TrimSpace(c.Query("protocol")))
			filtered := make([]liveTunnel, 0, len(list))
			for _, tn := range list {
				if proto != "" && tn.Protocol != proto {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(tn.ID+" "+tn.Public+" "+tn.Owner+" "+tn.RemoteIP), q) {
					continue
				}
				filtered = append(filtered, tn)
			}
			total := len(filtered)
			if offset >= total {
				c.JSON(http.StatusOK, gin.H{"success": true, "data": paginatedResult([]liveTunnel{}, total, page, limit)})
				return
			}
			end := offset + limit
			if end > total {
				end = total
			}
			c.JSON(http.StatusOK, gin.H{"success": true, "data": paginatedResult(filtered[offset:end], total, page, limit)})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": list})
	})
	g.GET("/history", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"success": true, "data": histStore.all()}) })
	g.GET("/events", func(c *gin.Context) {
		after, _ := strconv.ParseUint(c.Query("after"), 10, 64)
		limit, _ := strconv.Atoi(c.Query("limit"))
		if limit <= 0 || limit > eventRingSize {
			limit = eventRingSize
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": events().list(after, limit)})
	})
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
		if ok, page, limit, offset := parsePagination(c, 25); ok {
			claims, total, err := s.db.ListSubdomainClaimsPage("", c.Query("q"), limit, offset)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"success": true, "data": paginatedResult(claims, total, page, limit)})
			return
		}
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
			status := http.StatusInternalServerError
			message := "Không thể cập nhật quyền người dùng"
			switch {
			case errors.Is(err, database.ErrUserNotFound):
				status, message = http.StatusNotFound, "Không tìm thấy người dùng"
			case errors.Is(err, database.ErrLastAdministrator):
				status, message = http.StatusConflict, "Không thể hạ quyền quản trị viên cuối cùng"
			case errors.Is(err, database.ErrInvalidUserRole):
				status, message = http.StatusBadRequest, "role phải là admin hoặc user"
			default:
				log.Printf("[admin] changing user role: %v", err)
			}
			c.JSON(status, gin.H{"success": false, "error": message})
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
		if s.mail != nil {
			if u, err := s.db.GetUserByID(c.Param("id")); err == nil {
				s.mail.alert(u, mailer.AlertAPIKey, c)
			}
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
		ip := canonicalBlockIP(body.IP)
		s.blockIP(ip, time.Duration(body.Minutes)*time.Minute, body.Reason)
		// Disconnect existing tunnels from this IP.
		for _, t := range s.liveTunnels() {
			if canonicalBlockIP(t.RemoteIP) == ip {
				s.kickClient(t.ID)
			}
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
	g.DELETE("/blocks/:ip", func(c *gin.Context) {
		s.unblockIP(c.Param("ip"))
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	g.POST("/seo/indexnow", func(c *gin.Context) {
		n, status, err := s.submitIndexNow(true)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"urls": n, "status": status}})
	})

	g.GET("/site-settings", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"success": true, "data": siteStore.get()})
	})
	g.GET("/site-readiness", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"success": true, "data": s.siteReadiness()})
	})
	g.PUT("/site-settings", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		body, err := io.ReadAll(c.Request.Body)
		if err != nil || len(bytes.TrimSpace(body)) == 0 || bytes.TrimSpace(body)[0] != '{' {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Cấu hình phải là JSON object, tối đa 64 KiB"})
			return
		}
		if err := siteStore.update(func(v *siteSettings) error {
			key, last := v.IndexNowKey, v.IndexNowLast
			decoder := json.NewDecoder(bytes.NewReader(body))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(v); err != nil {
				return invalidSiteSetting("Dữ liệu cấu hình không hợp lệ hoặc vượt quá 64 KiB")
			}
			if err := decoder.Decode(&struct{}{}); err != io.EOF {
				return invalidSiteSetting("Chỉ chấp nhận một đối tượng cấu hình JSON")
			}
			v.IndexNowKey, v.IndexNowLast = key, last
			return nil
		}); err != nil {
			var validation *siteSettingsValidationError
			if errors.As(err, &validation) {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": validation.Error()})
			} else {
				log.Printf("[admin] saving site settings: %v", err)
				c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Không thể lưu cấu hình website"})
			}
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
			if !middleware.SessionAuthorized(c, "admin") {
				_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "Session no longer authorized"), time.Now().Add(time.Second))
				return errors.New("admin session no longer authorized")
			}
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
