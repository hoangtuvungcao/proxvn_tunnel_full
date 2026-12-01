package main

import (
	"log"
	"net/http"
	"strings"

	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"
	"proxvn/backend/internal/mailer"

	"github.com/gin-gonic/gin"
)

// registerAccountRoutes adds self-service endpoints for logged-in CLI users:
// their live tunnels, permanent subdomains and API key.
func (s *server) registerAccountRoutes(g *gin.RouterGroup) {
	me := g.Group("/me")
	uid := func(c *gin.Context) string { return database.NormID(c.GetString("user_id")) }

	me.GET("/summary", func(c *gin.Context) {
		mine := s.userTunnels(uid(c))
		claims, err := s.db.ListSubdomainClaims(uid(c))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Không tải được tên miền con"})
			return
		}
		st := serviceSettings()
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
			"tunnels": mine, "subdomains": claims,
			"limits": gin.H{"tunnels": st.MaxTunnelsPerUser, "subdomains": st.MaxSubdomainsPerUser},
			"server": gin.H{"tunnel_addr": s.configuredTunnelAddress(), "http_domain": s.httpBaseDomain(), "cert_pin": s.configuredCurrentCertPin(), "discovery_url": s.connectionDiscoveryURL()},
			"ssh":    s.sshPublicInfo(),
		}})
	})

	me.GET("/tunnels", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"success": true, "data": s.userTunnels(uid(c))})
	})

	me.POST("/tunnels/:id/stop", func(c *gin.Context) {
		id := c.Param("id")
		s.clientsMu.RLock()
		sess := s.clients[id]
		s.clientsMu.RUnlock()
		if sess == nil || sess.userID == "" || sess.userID != uid(c) {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Tunnel không tồn tại"})
			return
		}
		// Close the exact session whose owner was checked. Looking it up again
		// by ID could stop a different account if that ID was reused meanwhile.
		sess.Close()
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	me.GET("/subdomains", func(c *gin.Context) {
		claims, err := s.db.ListSubdomainClaims(uid(c))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Không tải được tên miền con"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": claims})
	})

	me.POST("/subdomains", func(c *gin.Context) {
		var body struct {
			Subdomain string `json:"subdomain"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Dữ liệu không hợp lệ"})
			return
		}
		sub := strings.ToLower(strings.TrimSpace(body.Subdomain))
		if len(sub) < 3 || len(sub) > 32 || !httpproxy.ValidateSubdomain(sub) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Tên miền con 3–32 ký tự, chỉ gồm a-z, 0-9 và dấu gạch ngang"})
			return
		}
		if s.httpProxy != nil && s.httpProxy.IsReserved(sub) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Tên này được hệ thống giữ lại"})
			return
		}
		// Registration checks permanent claims before publishing a tunnel.
		// Serialize claims with registration so neither can take an address
		// between the other's ownership check and commit.
		s.registrationMu.Lock()
		defer s.registrationMu.Unlock()
		isAdmin := c.GetString("role") == "admin"
		// Do not steal a name that someone is actively using right now.
		reservationKey := ""
		if s.httpProxy != nil && s.httpProxy.IsRegistered(sub) {
			owned := false
			s.clientsMu.RLock()
			for _, sess := range s.clients {
				if sess.protocol == "http" && sess.subdomain == sub && sess.userID == uid(c) {
					owned = true
					reservationKey = sess.key
					break
				}
			}
			s.clientsMu.RUnlock()
			if !owned {
				c.JSON(http.StatusConflict, gin.H{"success": false, "error": "Tên này đang được một tunnel khác sử dụng"})
				return
			}
		}
		// Temporary reconnect reservations have the same ownership protection
		// as live tunnels. An offline owner can reconnect before claiming the
		// name; a live owner proves possession through the checked session key.
		if s.reservations != nil {
			other, err := s.reservations.IsSubdomainReservedByOther(sub, reservationKey)
			if err != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Chưa kiểm tra được quyền sử dụng tên miền con, vui lòng thử lại"})
				return
			}
			if other {
				c.JSON(http.StatusConflict, gin.H{"success": false, "error": "Tên này đang được giữ để một tunnel kết nối lại"})
				return
			}
		}
		limit := serviceSettings().MaxSubdomainsPerUser
		if isAdmin {
			limit = 0
		}
		if err := s.db.ClaimSubdomainWithLimit(uid(c), sub, limit); err != nil {
			status, msg := http.StatusInternalServerError, "Không đăng ký được tên miền con"
			if err == database.ErrSubdomainTaken {
				status, msg = http.StatusConflict, "Tên miền con đã có người đăng ký"
			} else if err == database.ErrSubdomainLimitReached {
				status, msg = http.StatusForbidden, "Đã đạt giới hạn số tên miền con của tài khoản"
			}
			c.JSON(status, gin.H{"success": false, "error": msg})
			return
		}
		log.Printf("[account] %s claimed subdomain %s", c.GetString("username"), sub)
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	me.DELETE("/subdomains/:sub", func(c *gin.Context) {
		if err := s.db.ReleaseSubdomain(uid(c), c.Param("sub")); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Không tìm thấy"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	me.POST("/api-key", func(c *gin.Context) {
		key, err := s.db.RegenerateAPIKey(uid(c))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Không tạo được API key mới"})
			return
		}
		if s.mail != nil {
			if u, err := s.db.GetUserByID(uid(c)); err == nil {
				s.mail.alert(u, mailer.AlertAPIKey, c)
			}
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"api_key": key}})
	})
}

func (s *server) userTunnels(userID string) []liveTunnel {
	all := s.liveTunnels()
	out := make([]liveTunnel, 0)
	for _, t := range all {
		if userID != "" && t.ownerID == userID {
			out = append(out, t)
		}
	}
	return out
}
