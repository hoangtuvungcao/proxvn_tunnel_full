package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"proxvn/backend/internal/api"
	"proxvn/backend/internal/config"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/mailer"
	"proxvn/backend/internal/middleware"
	"proxvn/backend/internal/models"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// accountMail wires email into the account flows: verification, password
// reset, security alerts and opt-in announcements.
type accountMail struct {
	s      *server
	db     *database.Database
	m      *mailer.Mailer
	secret []byte

	bcMu sync.Mutex
	bc   broadcastState
}

type broadcastState struct {
	Running  bool   `json:"running"`
	Subject  string `json:"subject"`
	Total    int    `json:"total"`
	Sent     int    `json:"sent"`
	Failed   int    `json:"failed"`
	Error    string `json:"error,omitempty"`
	Started  int64  `json:"started,omitempty"`
	Finished int64  `json:"finished,omitempty"`
}

func newAccountMail(s *server, cfg *config.Config, db *database.Database) *accountMail {
	n := cfg.Notification
	m := mailer.New(mailer.Config{
		Enabled: n.SMTPEnabled, Host: n.SMTPHost, Port: n.SMTPPort, User: n.SMTPUser, Password: n.SMTPPassword,
		From: n.SMTPFrom, FromName: n.SMTPFromName, DailyLimit: n.SMTPDailyLimit,
	})
	return &accountMail{s: s, db: db, m: m, secret: []byte("proxvn-mail:" + cfg.Auth.JWTSecret)}
}

// siteURL is the public base URL used in links. It always comes from the
// configured domain, never from the request Host header, so a forged Host
// cannot redirect reset links to an attacker.
func (am *accountMail) siteURL() string {
	d := am.s.siteDomain()
	if d == "" || d == "localhost" {
		return "http://localhost:" + strconv.Itoa(am.s.listenPort)
	}
	return "https://" + d
}

func (am *accountMail) site() string {
	if d := am.s.siteDomain(); d != "" {
		return d
	}
	return "localhost"
}

func (am *accountMail) requireVerification() bool {
	// A mail outage must not silently grant access to unverified accounts.
	// Administrators can still sign in to restore mail or change this policy.
	return serviceSettings().RequireEmailVerification
}

func (am *accountMail) alertsOn() bool {
	return am.m.Enabled()
}

func (am *accountMail) alertEnabled(kind string) bool {
	if !am.alertsOn() {
		return false
	}
	category := kind
	if kind == mailer.AlertPasswordReset || kind == mailer.AlertEmailChange {
		category = mailer.AlertPasswordChg
	}
	enabled, configured := serviceSettings().SecurityAlerts[category]
	// Saved settings from before per-event controls should retain the previous
	// enabled-by-default behavior.
	return !configured || enabled
}

func mailTime() string { return time.Now().Format("15:04 02/01/2006 (MST)") }

func (am *accountMail) sendVerification(u *models.User) error {
	if !mailer.Deliverable(u.Email) {
		return mailer.ErrBadAddress
	}
	return am.m.QueueBuild(u.Email, func() (mailer.Message, error) {
		raw, err := am.db.CreateEmailToken(u.ID.String(), database.TokenVerify, u.Email, 24*time.Hour)
		if err != nil {
			return mailer.Message{}, err
		}
		return mailer.VerifyEmail(u.Lang, am.site(), u.Username, am.siteURL()+"/console/#/verify?token="+raw), nil
	})
}

// alert sends a security notice to a verified mailbox (never to an address
// nobody has confirmed, so these mails cannot be aimed at third parties).
func (am *accountMail) alert(u *models.User, kind string, c *gin.Context) {
	if !am.alertEnabled(kind) || u == nil || !u.EmailVerified || !mailer.Deliverable(u.Email) {
		return
	}
	ua := ""
	ip := ""
	if c != nil {
		ua, ip = c.Request.UserAgent(), c.ClientIP()
	}
	msg := mailer.SecurityAlert(u.Lang, am.site(), u.Username, kind, ip, ua, mailTime(), am.siteURL()+"/console/#/forgot")
	msg.To = u.Email
	if err := am.m.Queue(msg); err != nil && !errors.Is(err, mailer.ErrDisabled) {
		log.Printf("[mail] alert %s for %s not queued: %v", kind, u.Username, err)
	}
}

func (am *accountMail) unsubSig(userID string) string {
	h := hmac.New(sha256.New, am.secret)
	h.Write([]byte("unsub:" + database.NormID(userID)))
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func (am *accountMail) unsubURL(userID string) string {
	return am.siteURL() + "/api/public/unsubscribe?u=" + database.NormID(userID) + "&s=" + am.unsubSig(userID)
}

// hooks plugs verification and alerts into the generic auth handlers.
func (am *accountMail) hooks() api.Hooks {
	return api.Hooks{
		OnRegistered: func(c *gin.Context, u *models.User) bool {
			if am.m.Enabled() {
				if err := am.sendVerification(u); err != nil {
					log.Printf("[mail] verification for %s not queued: %v", u.Username, err)
				}
			}
			return am.requireVerification()
		},
		BeforeLogin: func(u *models.User) (string, string) {
			if am.requireVerification() && !u.EmailVerified && u.Role != models.UserRoleAdmin {
				return "Email chưa được xác thực. Hãy mở link trong hộp thư của bạn.", "email_not_verified"
			}
			return "", ""
		},
		OnLogin: func(c *gin.Context, u *models.User) {
			isNew, hadOthers := am.db.RecordLoginIP(u.ID.String(), c.ClientIP())
			if isNew && hadOthers {
				am.alert(u, mailer.AlertNewLogin, c)
			}
		},
		OnPasswordChanged: func(c *gin.Context, u *models.User) {
			am.db.DeleteEmailTokens(u.ID.String(), database.TokenReset)
			am.alert(u, mailer.AlertPasswordChg, c)
		},
	}
}

func fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"success": false, "error": msg})
}

func okJSON(c *gin.Context, data any) { c.JSON(http.StatusOK, gin.H{"success": true, "data": data}) }

// genericSent is returned whether or not an account exists, so these
// endpoints cannot be used to find out which emails are registered.
const genericSent = "Nếu thông tin khớp với một tài khoản, email đã được gửi."

func (am *accountMail) registerPublic(a *gin.RouterGroup) {
	a.POST("/auth/verify-email", middleware.RateLimitMiddleware(1, 5), func(c *gin.Context) {
		var body struct {
			Token string `json:"token"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			fail(c, http.StatusBadRequest, "Dữ liệu không hợp lệ")
			return
		}
		kind, err := am.db.ApplyEmailVerificationToken(body.Token)
		if err != nil {
			if errors.Is(err, database.ErrTokenInvalid) {
				fail(c, http.StatusBadRequest, "Link không hợp lệ hoặc đã hết hạn")
			} else {
				log.Printf("[account] email verification failed: %v", err)
				fail(c, http.StatusInternalServerError, "Không xác thực được email, hãy thử lại sau")
			}
			return
		}
		if kind == database.TokenVerify {
			kind = "verified"
		} else {
			kind = "email_changed"
		}
		okJSON(c, gin.H{"kind": kind})
	})

	a.POST("/auth/resend-verification", middleware.RateLimitMiddleware(1, 3), func(c *gin.Context) {
		var body struct {
			Login string `json:"login"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			fail(c, http.StatusBadRequest, "Dữ liệu không hợp lệ")
			return
		}
		if !am.m.Enabled() {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Verification email is temporarily unavailable", "code": "verification_unavailable"})
			return
		}
		login := strings.TrimSpace(body.Login)
		u, err := am.db.GetUserByUsername(login)
		if err != nil && strings.Contains(login, "@") {
			u, err = am.db.GetUserByEmail(login)
		}
		if err == nil && !u.EmailVerified {
			if err := am.sendVerification(u); err != nil {
				log.Printf("[mail] verification resend not queued: %v", err)
			}
		}
		okJSON(c, genericSent)
	})

	a.POST("/auth/forgot-password", middleware.RateLimitMiddleware(1, 3), func(c *gin.Context) {
		var body struct {
			Email string `json:"email"`
			Lang  string `json:"lang"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			fail(c, http.StatusBadRequest, "Dữ liệu không hợp lệ")
			return
		}
		if !am.m.Enabled() {
			fail(c, http.StatusServiceUnavailable, "Server chưa cấu hình gửi email, hãy liên hệ quản trị viên")
			return
		}
		login := strings.TrimSpace(body.Email)
		u, err := am.db.GetUserByEmail(login)
		if err != nil {
			u, err = am.db.GetUserByUsername(login)
		}
		if err == nil && mailer.Deliverable(u.Email) {
			qerr := am.m.QueueBuild(u.Email, func() (mailer.Message, error) {
				raw, terr := am.db.CreateEmailToken(u.ID.String(), database.TokenReset, u.Email, 30*time.Minute)
				if terr != nil {
					return mailer.Message{}, terr
				}
				lang := u.Lang
				if body.Lang == "en" || body.Lang == "vi" {
					lang = body.Lang
				}
				msg := mailer.ResetPassword(lang, am.site(), u.Username, am.siteURL()+"/console/#/reset?token="+raw, c.ClientIP())
				return msg, nil
			})
			if qerr != nil {
				log.Printf("[mail] reset for %s not queued: %v", u.Username, qerr)
			}
			log.Printf("[account] password reset requested for %s from %s", u.Username, c.ClientIP())
		}
		okJSON(c, genericSent)
	})

	a.POST("/auth/reset-password", middleware.RateLimitMiddleware(1, 5), func(c *gin.Context) {
		var body struct {
			Token    string `json:"token"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || !api.ValidPassword(body.Password) {
			fail(c, http.StatusBadRequest, "Mật khẩu mới cần tối thiểu 8 ký tự và tối đa 72 byte")
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(c, http.StatusInternalServerError, "Failed to process password")
			return
		}
		uid, err := am.db.ApplyPasswordResetToken(body.Token, string(hash))
		if err != nil {
			if errors.Is(err, database.ErrTokenInvalid) {
				fail(c, http.StatusBadRequest, "Link đặt lại mật khẩu không hợp lệ hoặc đã hết hạn")
			} else {
				log.Printf("[account] password reset failed: %v", err)
				fail(c, http.StatusInternalServerError, "Không đặt lại được mật khẩu, hãy thử lại sau")
			}
			return
		}
		if u, err := am.db.GetUserByID(uid); err == nil {
			log.Printf("[account] password reset completed for %s from %s", u.Username, c.ClientIP())
			am.alert(u, mailer.AlertPasswordReset, c)
		}
		okJSON(c, "ok")
	})
}

func (am *accountMail) registerProtected(p *gin.RouterGroup) {
	current := func(c *gin.Context) (*models.User, bool) {
		u, err := am.db.GetUserByID(c.GetString("user_id"))
		if err != nil {
			fail(c, http.StatusNotFound, "User not found")
			return nil, false
		}
		return u, true
	}

	p.PUT("/profile/email", middleware.RateLimitMiddleware(1, 3), func(c *gin.Context) {
		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || len(body.Password) > 72 {
			fail(c, http.StatusBadRequest, "Dữ liệu không hợp lệ")
			return
		}
		u, ok := current(c)
		if !ok {
			return
		}
		email := strings.TrimSpace(body.Email)
		if !mailer.Deliverable(email) || len(email) > 254 {
			fail(c, http.StatusBadRequest, "Địa chỉ email không hợp lệ")
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(body.Password)) != nil {
			fail(c, http.StatusForbidden, "Mật khẩu hiện tại không đúng")
			return
		}
		if strings.EqualFold(email, u.Email) {
			fail(c, http.StatusBadRequest, "Đây đã là email hiện tại")
			return
		}
		if am.db.EmailInUse(email, u.ID.String()) {
			fail(c, http.StatusConflict, "Email này đã được tài khoản khác sử dụng")
			return
		}
		if am.m == nil || !am.m.Enabled() {
			c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Email confirmation is temporarily unavailable", "code": "verification_unavailable"})
			return
		}
		if err := am.m.QueueBuild(email, func() (mailer.Message, error) {
			raw, err := am.db.CreatePendingEmailChange(u.ID.String(), email, 24*time.Hour)
			if err != nil {
				return mailer.Message{}, err
			}
			return mailer.ChangeEmail(u.Lang, am.site(), u.Username, am.siteURL()+"/console/#/verify?token="+raw), nil
		}); err != nil {
			if errors.Is(err, database.ErrEmailTokenRateLimited) || errors.Is(err, mailer.ErrRateLimited) || errors.Is(err, mailer.ErrQueueFull) {
				c.Header("Retry-After", "60")
				fail(c, http.StatusTooManyRequests, "Vui lòng chờ trước khi gửi yêu cầu đổi email khác")
			} else if errors.Is(err, mailer.ErrDisabled) {
				c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Email confirmation is temporarily unavailable", "code": "verification_unavailable"})
			} else if strings.Contains(err.Error(), "already in use") {
				fail(c, http.StatusConflict, "Email này đã được tài khoản khác sử dụng")
			} else if strings.Contains(err.Error(), "already current") {
				fail(c, http.StatusBadRequest, "Đây đã là email hiện tại")
			} else {
				log.Printf("[mail] pending email update failed for user %s: %v", u.ID.String(), err)
				fail(c, http.StatusInternalServerError, "Không thể gửi email xác nhận, hãy thử lại sau")
			}
			return
		}
		am.alert(u, mailer.AlertEmailChange, c)
		okJSON(c, gin.H{"pending": true})
	})

	p.DELETE("/profile/email", func(c *gin.Context) {
		if err := am.db.CancelPendingEmailChange(c.GetString("user_id")); err != nil {
			if errors.Is(err, database.ErrUserNotFound) {
				fail(c, http.StatusNotFound, "User not found")
			} else {
				fail(c, http.StatusInternalServerError, "Không hủy được yêu cầu đổi email")
			}
			return
		}
		okJSON(c, gin.H{"pending": false})
	})

	p.PUT("/profile/prefs", func(c *gin.Context) {
		var body struct {
			Lang           string `json:"lang"`
			MarketingOptIn bool   `json:"marketing_opt_in"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || (body.Lang != "vi" && body.Lang != "en") {
			fail(c, http.StatusBadRequest, "Dữ liệu không hợp lệ")
			return
		}
		if err := am.db.SetUserPrefs(c.GetString("user_id"), body.Lang, body.MarketingOptIn); err != nil {
			fail(c, http.StatusInternalServerError, err.Error())
			return
		}
		okJSON(c, "ok")
	})

	p.POST("/profile/resend-verification", middleware.RateLimitMiddleware(1, 3), func(c *gin.Context) {
		u, ok := current(c)
		if !ok {
			return
		}
		if u.EmailVerified {
			okJSON(c, "already verified")
			return
		}
		if err := am.sendVerification(u); err != nil {
			log.Printf("[mail] profile verification not queued for user %s: %v", u.ID.String(), err)
			if errors.Is(err, database.ErrEmailTokenRateLimited) || errors.Is(err, mailer.ErrRateLimited) {
				c.Header("Retry-After", "60")
				c.JSON(http.StatusTooManyRequests, gin.H{"success": false, "error": "Wait before requesting another verification email", "code": "verification_request_limited"})
			} else {
				c.JSON(http.StatusServiceUnavailable, gin.H{"success": false, "error": "Verification email is temporarily unavailable", "code": "verification_unavailable"})
			}
			return
		}
		okJSON(c, "sent")
	})
}

func (am *accountMail) registerUnsubscribe(pub *gin.RouterGroup) {
	page := func(c *gin.Context, title, body string) {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
		c.Header("Referrer-Policy", "no-referrer")
		c.String(http.StatusOK, `<!doctype html><html lang="vi"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>`+html.EscapeString(title)+`</title>`+
			`<style>body{font-family:system-ui,sans-serif;background:#f7f7f7;color:#171717;display:grid;place-items:center;min-height:100vh;margin:0;padding:16px}main{background:#fff;border:1px solid #dedede;border-radius:14px;padding:28px;max-width:440px}button{background:#171717;color:#fff;border:0;border-radius:10px;padding:11px 20px;font-weight:700;font-size:15px;cursor:pointer}button:hover{background:#404040}</style></head><body><main>`+body+`</main></body></html>`)
	}
	valid := func(c *gin.Context) (string, bool) {
		uid := database.NormID(c.Query("u"))
		sig := c.Query("s")
		return uid, uid != "" && hmac.Equal([]byte(sig), []byte(am.unsubSig(uid)))
	}
	pub.GET("/unsubscribe", func(c *gin.Context) {
		if _, ok := valid(c); !ok {
			page(c, "ProxVN", "<h2>Link không hợp lệ</h2><p>Invalid unsubscribe link.</p>")
			return
		}
		q := html.EscapeString(c.Request.URL.RawQuery)
		page(c, "Hủy nhận tin ProxVN", `<h2>Hủy nhận tin ProxVN</h2><p>Bạn sẽ không nhận email thông báo và khuyến mãi nữa. Email bảo mật quan trọng vẫn được gửi.</p><p style="color:#666666;font-size:14px">Stop receiving ProxVN news and offers. Important security mail is still sent.</p><form method="post" action="/api/public/unsubscribe?`+q+`"><button>Hủy đăng ký / Unsubscribe</button></form>`)
	})
	// POST is also the RFC 8058 one-click target used by Gmail's "Unsubscribe" button.
	pub.POST("/unsubscribe", func(c *gin.Context) {
		uid, ok := valid(c)
		if !ok || am.db.SetMarketingOptIn(uid, false) != nil {
			page(c, "ProxVN", "<h2>Link không hợp lệ</h2><p>Invalid unsubscribe link.</p>")
			return
		}
		page(c, "ProxVN", `<h2>Đã hủy đăng ký</h2><p>Bạn sẽ không nhận email thông báo nữa. Có thể bật lại trong Console → Tài khoản.</p><p style="color:#6b7086;font-size:14px">You are unsubscribed. Re-enable it any time in Console → Account.</p><p><a href="/">ProxVN</a></p>`)
	})
}

func (am *accountMail) registerAdmin(g *gin.RouterGroup) {
	g.GET("/mail", func(c *gin.Context) {
		n := 0
		if list, err := am.db.ListAnnouncementRecipients(); err == nil {
			n = len(list)
		}
		am.bcMu.Lock()
		bc := am.bc
		am.bcMu.Unlock()
		st := am.m.Status()
		st["recipients"] = n
		st["broadcast"] = bc
		if am.m.Enabled() {
			st["quota_left"] = am.m.QuotaLeft()
		}
		okJSON(c, st)
	})

	g.POST("/mail/test", func(c *gin.Context) {
		var body struct {
			To string `json:"to"`
		}
		_ = c.ShouldBindJSON(&body)
		to := strings.TrimSpace(body.To)
		if to == "" {
			if u, err := am.db.GetUserByID(c.GetString("user_id")); err == nil {
				to = u.Email
			}
		}
		msg := mailer.Test(am.site())
		msg.To = to
		ctx, cancel := context.WithTimeout(c.Request.Context(), 40*time.Second)
		defer cancel()
		if err := am.m.Send(ctx, msg); err != nil {
			fail(c, http.StatusBadGateway, err.Error())
			return
		}
		log.Printf("[admin] %s sent a test email", c.GetString("username"))
		okJSON(c, gin.H{"to": to})
	})

	g.POST("/mail/broadcast", func(c *gin.Context) {
		var body struct {
			Subject string `json:"subject"`
			Body    string `json:"body"`
			Test    bool   `json:"test"`
		}
		_ = c.ShouldBindJSON(&body)
		body.Subject = strings.TrimSpace(body.Subject)
		body.Body = strings.TrimSpace(body.Body)
		if body.Subject == "" || body.Body == "" || len(body.Subject) > 150 || len(body.Body) > 20000 || strings.ContainsAny(body.Subject, "\r\n") {
			fail(c, http.StatusBadRequest, "Cần tiêu đề (tối đa 150 ký tự) và nội dung")
			return
		}
		if !am.m.Enabled() {
			fail(c, http.StatusServiceUnavailable, mailer.ErrDisabled.Error())
			return
		}
		if body.Test {
			u, err := am.db.GetUserByID(c.GetString("user_id"))
			if err != nil {
				fail(c, http.StatusNotFound, "User not found")
				return
			}
			msg := mailer.Announcement(u.Lang, am.site(), body.Subject, body.Body, am.unsubURL(u.ID.String()))
			msg.To = u.Email
			ctx, cancel := context.WithTimeout(c.Request.Context(), 40*time.Second)
			defer cancel()
			if err := am.m.Send(ctx, msg); err != nil {
				fail(c, http.StatusBadGateway, err.Error())
				return
			}
			okJSON(c, gin.H{"to": u.Email})
			return
		}
		list, err := am.db.ListAnnouncementRecipients()
		if err != nil {
			fail(c, http.StatusInternalServerError, err.Error())
			return
		}
		if len(list) == 0 {
			fail(c, http.StatusBadRequest, "Chưa có người dùng nào đã xác thực email và đồng ý nhận tin")
			return
		}
		am.bcMu.Lock()
		if am.bc.Running {
			am.bcMu.Unlock()
			fail(c, http.StatusConflict, "Đang có một đợt gửi chưa xong")
			return
		}
		am.bc = broadcastState{Running: true, Subject: body.Subject, Total: len(list), Started: time.Now().Unix()}
		am.bcMu.Unlock()
		log.Printf("[admin] %s started an announcement to %d users: %q", c.GetString("username"), len(list), body.Subject)
		go am.runBroadcast(list, body.Subject, body.Body)
		okJSON(c, gin.H{"total": len(list)})
	})

	g.POST("/users/:id/verify", func(c *gin.Context) {
		if err := am.db.SetEmailVerified(c.Param("id"), true); err != nil {
			fail(c, http.StatusInternalServerError, err.Error())
			return
		}
		okJSON(c, "ok")
	})
}

// runBroadcast sends one message every 2 s: gentle on Gmail's limits and
// keeps the account from being flagged as a spammer.
func (am *accountMail) runBroadcast(list []*models.User, subject, body string) {
	for _, u := range list {
		msg := mailer.Announcement(u.Lang, am.site(), subject, body, am.unsubURL(u.ID.String()))
		msg.To = u.Email
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		err := am.m.Send(ctx, msg)
		cancel()
		am.bcMu.Lock()
		if err != nil {
			am.bc.Failed++
			if errors.Is(err, mailer.ErrQuota) {
				am.bc.Error = "Hết hạn mức gửi trong 24 giờ, phần còn lại chưa được gửi"
				am.bcMu.Unlock()
				break
			}
			if !errors.Is(err, mailer.ErrBadAddress) {
				am.bc.Error = err.Error()
			}
		} else {
			am.bc.Sent++
		}
		am.bcMu.Unlock()
		time.Sleep(2 * time.Second)
	}
	am.bcMu.Lock()
	am.bc.Running = false
	am.bc.Finished = time.Now().Unix()
	log.Printf("[mail] announcement %q done: %d sent, %d failed", am.bc.Subject, am.bc.Sent, am.bc.Failed)
	am.bcMu.Unlock()
}
