package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/models"
)

// enforceEmailVerification checks the current account and policy on every
// protected request, including JWTs issued before verification was required.
// Account recovery stays available so an existing session can be verified.
func (s *server) enforceEmailVerification() gin.HandlerFunc {
	return func(c *gin.Context) {
		required := serviceSettings().RequireEmailVerification
		c.Set("email_verification_required", required)
		c.Set("verification_email_available", s.mail != nil && s.mail.m != nil && s.mail.m.Enabled())
		u, err := s.db.GetUserByID(c.GetString("user_id"))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Account temporarily unavailable"})
			return
		}
		blocked := required && !u.EmailVerified && u.Role != models.UserRoleAdmin
		c.Set("email_verification_blocked", blocked)
		if !blocked {
			c.Next()
			return
		}
		recovery := c.Request.Method + " " + c.FullPath()
		switch recovery {
		case "GET /api/profile", "PUT /api/profile/password", "PUT /api/profile/email", "DELETE /api/profile/email", "PUT /api/profile/prefs", "POST /api/profile/resend-verification",
			"PUT /api/profile/display-name", "POST /api/profile/avatar", "GET /api/profile/avatar", "DELETE /api/profile/avatar", "GET /api/profile/export":
			c.Next()
		default:
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "error": "Verify your email before using account features", "code": "email_not_verified"})
		}
	}
}
