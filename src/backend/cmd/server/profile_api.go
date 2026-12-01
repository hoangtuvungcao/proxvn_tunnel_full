package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/middleware"
)

const (
	maxAvatarDimension = 4096
	maxAvatarPixels    = 8_000_000
)

var errAvatarTooLarge = errors.New("normalized avatar exceeds size limit")

type cappedImageBuffer struct {
	bytes.Buffer
	limit int
}

func (b *cappedImageBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errAvatarTooLarge
	}
	return b.Buffer.Write(p)
}

// sanitizeAvatar accepts only raster JPEG/PNG, applies strict decode bounds,
// composites transparent pixels on white, and re-encodes to strip metadata.
func sanitizeAvatar(raw []byte) ([]byte, error) {
	if len(raw) == 0 || len(raw) > database.MaxAvatarBytes {
		return nil, errAvatarTooLarge
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") || config.Width < 1 || config.Height < 1 || config.Width > maxAvatarDimension || config.Height > maxAvatarDimension || uint64(config.Width)*uint64(config.Height) > maxAvatarPixels {
		return nil, errors.New("avatar must be a bounded JPEG or PNG image")
	}
	decoded, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, errors.New("avatar image could not be decoded")
	}
	bounds := decoded.Bounds()
	clean := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(clean, clean.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(clean, clean.Bounds(), decoded, bounds.Min, draw.Over)
	encoded := &cappedImageBuffer{limit: database.MaxAvatarBytes}
	if err := jpeg.Encode(encoded, clean, &jpeg.Options{Quality: 84}); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

// registerProfileRoutes wires owner-scoped profile endpoints. Authentication
// and the email-verification policy are attached by the caller's route group.
func (s *server) registerProfileRoutes(p *gin.RouterGroup) {
	p.PUT("/profile/display-name", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var body struct {
			DisplayName string `json:"display_name"`
		}
		if err := decodeProfileJSON(c, &body); err != nil {
			profileFail(c, http.StatusBadRequest, "Invalid profile request")
			return
		}
		name := strings.TrimSpace(body.DisplayName)
		if !validDisplayName(name) {
			profileFail(c, http.StatusBadRequest, "Display name must be at most 64 characters and contain no control characters")
			return
		}
		if err := s.db.SetUserDisplayName(c.GetString("user_id"), name); err != nil {
			profileFail(c, http.StatusInternalServerError, "Could not update display name")
			return
		}
		profileOK(c, gin.H{"display_name": name})
	})

	p.POST("/profile/avatar", middleware.RateLimitMiddleware(1, 2), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if c.Request.ContentLength > database.MaxAvatarBytes+(64<<10) {
			profileFail(c, http.StatusRequestEntityTooLarge, "Avatar upload exceeds 2 MiB")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, database.MaxAvatarBytes+(64<<10))
		reader, err := c.Request.MultipartReader()
		if err != nil {
			profileFail(c, http.StatusBadRequest, "Expected multipart field `avatar`")
			return
		}
		part, err := reader.NextPart()
		if err != nil || part.FormName() != "avatar" || part.FileName() == "" {
			profileFail(c, http.StatusBadRequest, "Expected multipart field `avatar`")
			return
		}
		raw, err := io.ReadAll(io.LimitReader(part, database.MaxAvatarBytes+1))
		_ = part.Close()
		if err != nil || len(raw) > database.MaxAvatarBytes {
			profileFail(c, http.StatusRequestEntityTooLarge, "Avatar upload exceeds 2 MiB")
			return
		}
		if extra, err := reader.NextPart(); err == nil {
			_ = extra.Close()
			profileFail(c, http.StatusBadRequest, "Only one avatar file is allowed")
			return
		} else if !errors.Is(err, io.EOF) {
			profileFail(c, http.StatusBadRequest, "Invalid multipart upload")
			return
		}
		clean, err := sanitizeAvatar(raw)
		if err != nil {
			profileFail(c, http.StatusBadRequest, "Avatar must be a valid JPEG or PNG image with bounded dimensions")
			return
		}
		if err := s.db.SetUserAvatar(c.GetString("user_id"), clean); err != nil {
			profileFail(c, http.StatusInternalServerError, "Could not save avatar")
			return
		}
		profileOK(c, gin.H{"avatar_url": "/api/profile/avatar"})
	})

	p.GET("/profile/avatar", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		avatar, err := s.db.GetUserAvatar(c.GetString("user_id"))
		if err != nil {
			profileFail(c, http.StatusNotFound, "Avatar not found")
			return
		}
		c.Data(http.StatusOK, "image/jpeg", avatar)
	})

	p.DELETE("/profile/avatar", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if err := s.db.DeleteUserAvatar(c.GetString("user_id")); err != nil {
			profileFail(c, http.StatusNotFound, "User not found")
			return
		}
		profileOK(c, gin.H{"avatar_url": ""})
	})

	p.GET("/profile/export", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		user, err := s.db.GetUserByID(c.GetString("user_id"))
		if err != nil {
			profileFail(c, http.StatusNotFound, "User not found")
			return
		}
		tunnels, err := s.db.GetTunnelsByUserID(user.ID.String())
		if err != nil {
			profileFail(c, http.StatusInternalServerError, "Could not export account data")
			return
		}
		claims, err := s.db.ListSubdomainClaims(user.ID.String())
		if err != nil {
			profileFail(c, http.StatusInternalServerError, "Could not export account data")
			return
		}
		exportTunnels := make([]map[string]any, 0, len(tunnels))
		for _, tunnel := range tunnels {
			exportTunnels = append(exportTunnels, map[string]any{
				"id": tunnel.ID, "name": tunnel.Name, "protocol": tunnel.Protocol,
				"local_host": tunnel.LocalHost, "local_port": tunnel.LocalPort,
				"public_port": tunnel.PublicPort, "status": tunnel.Status,
				"created_at": tunnel.CreatedAt, "updated_at": tunnel.UpdatedAt, "last_seen": tunnel.LastSeen,
			})
		}
		payload := gin.H{
			"exported_at": time.Now().UTC(),
			"account": gin.H{
				"id": user.ID, "username": user.Username, "display_name": user.DisplayName,
				"email": user.Email, "email_verified": user.EmailVerified,
				"lang": user.Lang, "marketing_opt_in": user.MarketingOptIn,
				"role": user.Role, "created_at": user.CreatedAt, "updated_at": user.UpdatedAt,
				"avatar_available": user.AvatarAvailable,
			},
			"tunnels":          exportTunnels,
			"subdomain_claims": claims,
		}
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Header("Content-Disposition", `attachment; filename="proxvn-account-export.json"`)
		c.JSON(http.StatusOK, gin.H{"success": true, "data": payload})
	})
}

func decodeProfileJSON(c *gin.Context, out any) error {
	decoder := json.NewDecoder(io.LimitReader(c.Request.Body, 8<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("unexpected trailing JSON")
	}
	return nil
}

func validDisplayName(name string) bool {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > 64 || len(name) > 256 {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func profileFail(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"success": false, "error": message})
}

func profileOK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

func (s *server) register2FARoutes(p *gin.RouterGroup, authSvc *auth.AuthService) {
	if authSvc == nil {
		return
	}
	p.POST("/profile/2fa/setup", middleware.RateLimitMiddleware(1, 5), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		user, err := s.db.GetUserByID(c.GetString("user_id"))
		if err != nil {
			profileFail(c, http.StatusNotFound, "User not found")
			return
		}
		if user.TOTPEnabled {
			profileFail(c, http.StatusConflict, "Xác thực 2 lớp (2FA) đang bật; hãy tắt trước khi tạo mã mới")
			return
		}
		secret, err := auth.GenerateTOTPSecret()
		if err != nil {
			profileFail(c, http.StatusInternalServerError, "Không tạo được khóa 2FA")
			return
		}
		sealed, err := authSvc.EncryptTOTPSecret(secret)
		if err != nil {
			profileFail(c, http.StatusInternalServerError, "Không mã hóa được khóa 2FA")
			return
		}
		if err := s.db.SetPendingTOTPSecret(user.ID.String(), sealed); err != nil {
			profileFail(c, http.StatusInternalServerError, "Không lưu được cấu hình 2FA")
			return
		}
		issuer := "ProxVN"
		if domain := s.siteDomain(); domain != "" {
			issuer = "ProxVN (" + domain + ")"
		}
		uri := auth.TOTPAuthURI(issuer, user.Username, secret)
		qrSVG, err := auth.RenderTOTPQRSVG(uri)
		if err != nil {
			profileFail(c, http.StatusInternalServerError, "Không tạo được mã QR")
			return
		}
		profileOK(c, gin.H{"secret": secret, "otpauth_uri": uri, "qr_svg": qrSVG})
	})

	p.POST("/profile/2fa/enable", middleware.RateLimitMiddleware(2, 5), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var body struct {
			Code string `json:"code"`
		}
		if err := decodeProfileJSON(c, &body); err != nil {
			profileFail(c, http.StatusBadRequest, "Yêu cầu không hợp lệ")
			return
		}
		user, err := s.db.GetUserByID(c.GetString("user_id"))
		if err != nil {
			profileFail(c, http.StatusNotFound, "User not found")
			return
		}
		if user.TOTPEnabled {
			profileFail(c, http.StatusConflict, "2FA đã được bật")
			return
		}
		if user.TOTPSecret == "" {
			profileFail(c, http.StatusBadRequest, "Hãy tạo mã QR 2FA trước")
			return
		}
		secret, err := authSvc.DecryptTOTPSecret(user.TOTPSecret)
		if err != nil {
			profileFail(c, http.StatusInternalServerError, "Không đọc được khóa 2FA")
			return
		}
		step, ok := auth.VerifyTOTPCode(secret, body.Code, time.Now())
		if !ok {
			profileFail(c, http.StatusBadRequest, "Mã xác thực 6 số không đúng hoặc đã hết hạn")
			return
		}
		if err := s.db.EnableTOTP(user.ID.String(), step); err != nil {
			profileFail(c, http.StatusInternalServerError, "Không kích hoạt được 2FA")
			return
		}
		profileOK(c, gin.H{"totp_enabled": true})
	})

	p.POST("/profile/2fa/disable", middleware.RateLimitMiddleware(1, 5), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var body struct {
			CurrentPassword string `json:"current_password"`
			Code            string `json:"code"`
		}
		if err := decodeProfileJSON(c, &body); err != nil || body.CurrentPassword == "" || len(body.CurrentPassword) > 72 {
			profileFail(c, http.StatusBadRequest, "Cần nhập mật khẩu hiện tại và mã 6 số")
			return
		}
		user, err := s.db.GetUserByID(c.GetString("user_id"))
		if err != nil {
			profileFail(c, http.StatusNotFound, "User not found")
			return
		}
		if !user.TOTPEnabled {
			profileFail(c, http.StatusBadRequest, "2FA chưa được bật")
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(body.CurrentPassword)) != nil {
			profileFail(c, http.StatusForbidden, "Mật khẩu hiện tại không đúng")
			return
		}
		secret, err := authSvc.DecryptTOTPSecret(user.TOTPSecret)
		if err != nil {
			profileFail(c, http.StatusInternalServerError, "Không đọc được khóa 2FA")
			return
		}
		step, ok := auth.VerifyTOTPCode(secret, body.Code, time.Now())
		if !ok {
			profileFail(c, http.StatusBadRequest, "Mã xác thực 6 số không đúng")
			return
		}
		consumed, err := s.db.ConsumeTOTPStep(user.ID.String(), step)
		if err != nil || !consumed {
			profileFail(c, http.StatusBadRequest, "Mã xác thực đã được sử dụng, hãy chờ mã mới")
			return
		}
		if err := s.db.DisableTOTP(user.ID.String()); err != nil {
			profileFail(c, http.StatusInternalServerError, "Không tắt được 2FA")
			return
		}
		profileOK(c, gin.H{"totp_enabled": false})
	})
}
