package main

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"proxvn/backend/internal/database"
	httpproxy "proxvn/backend/internal/http"

	"github.com/gin-gonic/gin"
)

// registerAccountRoutes adds self-service endpoints for logged-in CLI users:
// their live tunnels, permanent subdomains and API key.
func (s *server) registerAccountRoutes(g *gin.RouterGroup) {
	me := g.Group("/me")
	uid := func(c *gin.Context) string { return database.NormID(c.GetString("user_id")) }

	me.GET("/summary", func(c *gin.Context) {
		mine := s.userTunnels(uid(c))
		claims, _ := s.db.ListSubdomainClaims(uid(c))
		st := serviceSettings()
		c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
			"tunnels": mine, "subdomains": claims,
			"limits": gin.H{"tunnels": st.MaxTunnelsPerUser, "subdomains": st.MaxSubdomainsPerUser},
			"server": gin.H{"tunnel_addr": s.tunnelHost() + ":" + strconv.Itoa(s.listenPort+1), "http_domain": s.httpBaseDomain(), "cert_pin": s.controlCertPin()},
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
		s.kickClient(id)
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	me.GET("/subdomains", func(c *gin.Context) {
		claims, err := s.db.ListSubdomainClaims(uid(c))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": claims})
	})

	me.POST("/subdomains", func(c *gin.Context) {
		var body struct {
			Subdomain string `json:"subdomain"`
		}
		_ = c.ShouldBindJSON(&body)
		sub := strings.ToLower(strings.TrimSpace(body.Subdomain))
		if len(sub) < 3 || len(sub) > 32 || !httpproxy.ValidateSubdomain(sub) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Tên miền con 3–32 ký tự, chỉ gồm a-z, 0-9 và dấu gạch ngang"})
			return
		}
		if s.httpProxy != nil && s.httpProxy.IsReserved(sub) {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Tên này được hệ thống giữ lại"})
			return
		}
		claims, _ := s.db.ListSubdomainClaims(uid(c))
		isAdmin := c.GetString("role") == "admin"
		if limit := serviceSettings().MaxSubdomainsPerUser; !isAdmin && limit > 0 && len(claims) >= limit {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Đã đạt giới hạn số tên miền con của tài khoản"})
			return
		}
		// Do not steal a name that someone is actively using right now.
		if s.httpProxy != nil && s.httpProxy.IsRegistered(sub) {
			owned := false
			for _, t := range s.userTunnels(uid(c)) {
				if t.Subdomain == sub {
					owned = true
				}
			}
			if !owned {
				c.JSON(http.StatusConflict, gin.H{"success": false, "error": "Tên này đang được một tunnel khác sử dụng"})
				return
			}
		}
		if err := s.db.ClaimSubdomain(uid(c), sub); err != nil {
			status, msg := http.StatusInternalServerError, err.Error()
			if err == database.ErrSubdomainTaken {
				status, msg = http.StatusConflict, "Tên miền con đã có người đăng ký"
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
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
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
