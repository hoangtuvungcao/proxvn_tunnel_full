package api

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"golang.org/x/crypto/bcrypt"
)

var startTime = time.Now()

type Handler struct {
	db          *database.Database
	authService *auth.AuthService
	// Hooks lets the server add email verification and security alerts
	// without this package knowing about mail or site settings.
	Hooks Hooks
}

// Hooks are optional callbacks around account events.
type Hooks struct {
	// OnRegistered runs after a self-service sign-up. Returning true means
	// the account must verify its email before it can sign in.
	OnRegistered func(c *gin.Context, u *models.User) (verificationRequired bool)
	// BeforeLogin may refuse a sign-in after the password was checked.
	// It returns an error message and a machine-readable code.
	BeforeLogin func(u *models.User) (msg, code string)
	// OnLogin runs after a successful sign-in.
	OnLogin func(c *gin.Context, u *models.User)
	// OnPasswordChanged runs after the user changed their own password.
	OnPasswordChanged func(c *gin.Context, u *models.User)
}

func NewHandler(db *database.Database, authService *auth.AuthService) *Handler {
	return &Handler{
		db:          db,
		authService: authService,
	}
}

// ============================================
// AUTH HANDLERS
// ============================================

func (h *Handler) Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
		TOTPCode string `json:"totp_code"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Invalid request",
		})
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) > 254 || len(req.Password) > 72 {
		c.JSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "Invalid credentials"})
		return
	}

	user, err := h.db.GetUserByUsername(req.Username)
	if err != nil && strings.Contains(req.Username, "@") {
		user, err = h.db.GetUserByEmail(req.Username)
	}
	if err != nil {
		// Keep the expensive password check on unknown accounts as well, so
		// response timing cannot trivially enumerate registered usernames.
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), []byte(req.Password))
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "Invalid credentials",
		})
		return
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, models.APIResponse{
			Success: false,
			Error:   "Invalid credentials",
		})
		return
	}

	if h.Hooks.BeforeLogin != nil {
		if msg, code := h.Hooks.BeforeLogin(user); msg != "" {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": msg, "code": code})
			return
		}
	}

	if user.TOTPEnabled {
		if strings.TrimSpace(req.TOTPCode) == "" {
			challenge, err := h.authService.Generate2FAChallenge(user)
			if err != nil {
				c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to initiate 2FA challenge"})
				return
			}
			c.JSON(http.StatusOK, models.APIResponse{
				Success: true,
				Data: map[string]interface{}{
					"totp_required":   true,
					"challenge_token": challenge,
				},
			})
			return
		}
		if !h.verifyUserTOTP(user, req.TOTPCode) {
			c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "Invalid 2FA verification code", "code": "invalid_totp"})
			return
		}
	}

	h.finishLogin(c, user)
}

// Verify2FALogin exchanges a password-verified 2FA challenge token + 6-digit TOTP code for a session JWT.
func (h *Handler) Verify2FALogin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		ChallengeToken string `json:"challenge_token" binding:"required"`
		TOTPCode       string `json:"totp_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid 2FA verification request"})
		return
	}
	claims, err := h.authService.Validate2FAChallenge(req.ChallengeToken)
	if err != nil {
		c.JSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "2FA session expired, please sign in again"})
		return
	}
	user, err := h.db.GetUserByID(claims.UserID)
	if err != nil || !h.authService.MatchesUser(claims, user) || !user.TOTPEnabled {
		c.JSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "2FA session expired, please sign in again"})
		return
	}
	if h.Hooks.BeforeLogin != nil {
		if msg, code := h.Hooks.BeforeLogin(user); msg != "" {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": msg, "code": code})
			return
		}
	}
	if !h.verifyUserTOTP(user, req.TOTPCode) {
		c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "Invalid 2FA verification code", "code": "invalid_totp"})
		return
	}
	h.finishLogin(c, user)
}

func (h *Handler) verifyUserTOTP(user *models.User, code string) bool {
	if user == nil || !user.TOTPEnabled || user.TOTPSecret == "" {
		return false
	}
	plain, err := h.authService.DecryptTOTPSecret(user.TOTPSecret)
	if err != nil {
		return false
	}
	step, ok := auth.VerifyTOTPCode(plain, code, time.Now())
	if !ok {
		return false
	}
	consumed, err := h.db.ConsumeTOTPStep(user.ID.String(), step)
	return err == nil && consumed
}

func (h *Handler) finishLogin(c *gin.Context, user *models.User) {
	token, err := h.authService.GenerateToken(user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to generate token",
		})
		return
	}

	if h.Hooks.OnLogin != nil {
		h.Hooks.OnLogin(c, user)
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data: map[string]interface{}{
			"token":    token,
			"username": user.Username,
			"role":     user.Role,
		},
	})
}

func (h *Handler) Register(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		Username       string `json:"username" binding:"required"`
		Email          string `json:"email" binding:"required,email"`
		Password       string `json:"password" binding:"required"`
		Lang           string `json:"lang"`
		MarketingOptIn bool   `json:"marketing_opt_in"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Invalid request",
		})
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !validUsername(req.Username) || len(req.Email) > 254 || !ValidPassword(req.Password) {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Username must be 3–50 letters, digits, dots, underscores or hyphens; password must have at least 8 characters and at most 72 bytes"})
		return
	}
	if h.db.EmailInUse(req.Email, "") {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Username or email already exists"})
		return
	}
	if req.Lang != "en" {
		req.Lang = "vi"
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to process password",
		})
		return
	}

	user := &models.User{
		ID:       uuid.New(),
		Username: req.Username,
		Email:    req.Email,
		Password: string(hashedPassword),
		Role:     models.UserRoleUser,
		APIKey:   database.NewAPIKey(),
		Lang:     req.Lang,

		MarketingOptIn: req.MarketingOptIn,
	}

	if err := h.db.CreateUser(user); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Username or email already exists",
		})
		return
	}

	data := map[string]interface{}{"user_id": user.ID, "username": user.Username}
	if h.Hooks.OnRegistered != nil && h.Hooks.OnRegistered(c, user) {
		// The API key is only handed out after the email is verified.
		data["verification_required"] = true
	} else {
		data["api_key"] = user.APIKey
	}
	c.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: data})
}

func (h *Handler) GetProfile(c *gin.Context) {
	username := c.GetString("username")

	user, err := h.db.GetUserByUsername(username)
	if err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{
			Success: false,
			Error:   "User not found",
		})
		return
	}

	key := user.APIKey
	if c.GetBool("email_verification_blocked") {
		key = ""
	}
	avatarURL := ""
	if user.AvatarAvailable {
		avatarURL = "/api/profile/avatar"
	}
	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data: map[string]interface{}{
			"id":            user.ID,
			"username":      user.Username,
			"email":         user.Email,
			"role":          user.Role,
			"api_key":       key,
			"display_name":  user.DisplayName,
			"avatar_url":    avatarURL,
			"pending_email": user.PendingEmail,

			"email_verified":               user.EmailVerified,
			"email_verification_required":  c.GetBool("email_verification_required"),
			"email_verification_blocked":   c.GetBool("email_verification_blocked"),
			"verification_email_available": c.GetBool("verification_email_available"),
			"lang":                         user.Lang,
			"marketing_opt_in":             user.MarketingOptIn,
			"totp_enabled":                 user.TOTPEnabled,
		},
	})
}

// ChangePassword lets a logged-in user change their own password.
func (h *Handler) ChangePassword(c *gin.Context) {
	var req struct {
		Current string `json:"current_password" binding:"required"`
		New     string `json:"new_password" binding:"required,min=8"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Mật khẩu mới tối thiểu 8 ký tự"})
		return
	}
	if !ValidPassword(req.New) || len(req.Current) > 72 {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Mật khẩu mới cần tối thiểu 8 ký tự và tối đa 72 byte"})
		return
	}
	user, err := h.db.GetUserByUsername(c.GetString("username"))
	if err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "User not found"})
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(req.Current)) != nil {
		c.JSON(http.StatusForbidden, models.APIResponse{Success: false, Error: "Mật khẩu hiện tại không đúng"})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.New), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to process password"})
		return
	}
	if err := h.db.UpdateUserPassword(user.ID.String(), string(hash)); err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Không cập nhật được mật khẩu"})
		return
	}
	if h.Hooks.OnPasswordChanged != nil {
		h.Hooks.OnPasswordChanged(c, user)
	}
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: "ok"})
}

// ============================================
// ADMIN - USER MANAGEMENT
// ============================================

func serializeAdminUser(user *models.User) map[string]interface{} {
	return map[string]interface{}{
		"id":               user.ID,
		"username":         user.Username,
		"email":            user.Email,
		"role":             user.Role,
		"created_at":       user.CreatedAt,
		"email_verified":   user.EmailVerified,
		"marketing_opt_in": user.MarketingOptIn,
		"totp_enabled":     user.TOTPEnabled,
	}
}

func (h *Handler) GetAllUsers(c *gin.Context) {
	if c.Query("page") != "" || c.Query("limit") != "" {
		page, err := strconv.Atoi(c.Query("page"))
		if err != nil || page < 1 {
			page = 1
		}
		limit, err := strconv.Atoi(c.Query("limit"))
		if err != nil || limit < 1 {
			limit = 25
		}
		if limit > 100 {
			limit = 100
		}
		users, total, err := h.db.ListUsersPage(c.Query("role"), c.Query("q"), limit, (page-1)*limit)
		if err != nil {
			c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to fetch users"})
			return
		}
		sanitized := make([]map[string]interface{}, len(users))
		for i, u := range users {
			sanitized[i] = serializeAdminUser(u)
		}
		totalPages := (total + limit - 1) / limit
		if totalPages < 1 {
			totalPages = 1
		}
		c.JSON(http.StatusOK, models.APIResponse{
			Success: true,
			Data: gin.H{
				"items":       sanitized,
				"total":       total,
				"page":        page,
				"limit":       limit,
				"total_pages": totalPages,
			},
		})
		return
	}

	users, err := h.db.GetAllUsers()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch users",
		})
		return
	}

	// Don't send passwords
	sanitized := make([]map[string]interface{}, len(users))
	for i, user := range users {
		sanitized[i] = serializeAdminUser(user)
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    sanitized,
	})
}

func (h *Handler) CreateUserByAdmin(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required"`
		Role     string `json:"role" binding:"omitempty,oneof=admin user"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Invalid request",
		})
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !validUsername(req.Username) || len(req.Email) > 254 || !ValidPassword(req.Password) {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid username, email or password (minimum 8 characters, maximum 72 bytes)"})
		return
	}
	if h.db.EmailInUse(req.Email, "") {
		c.JSON(http.StatusConflict, models.APIResponse{Success: false, Error: "Username or email already exists"})
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to process password",
		})
		return
	}

	role := req.Role
	if role == "" {
		role = models.UserRoleUser
	}

	user := &models.User{
		ID:       uuid.New(),
		Username: req.Username,
		Email:    req.Email,
		Password: string(hashedPassword),
		Role:     role,
		APIKey:   database.NewAPIKey(),
		// The administrator vouches for addresses they enter themselves.
		EmailVerified: true,
	}

	if err := h.db.CreateUser(user); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Failed to create user",
		})
		return
	}

	c.JSON(http.StatusCreated, models.APIResponse{
		Success: true,
		Data: map[string]interface{}{
			"id":       user.ID,
			"username": user.Username,
			"email":    user.Email,
			"role":     user.Role,
			"api_key":  user.APIKey,
		},
	})
}

func (h *Handler) DeleteUser(c *gin.Context) {
	userID := c.Param("id")
	if id, err := uuid.Parse(userID); err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid user ID"})
		return
	}

	// Don't allow deleting yourself
	currentUserID := c.GetString("user_id")
	if database.NormID(userID) == database.NormID(currentUserID) {
		c.JSON(http.StatusBadRequest, models.APIResponse{
			Success: false,
			Error:   "Cannot delete your own account",
		})
		return
	}

	if err := h.db.DeleteUser(userID); err != nil {
		if errors.Is(err, database.ErrUserNotFound) {
			c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "User not found"})
			return
		}
		if errors.Is(err, database.ErrLastAdministrator) {
			c.JSON(http.StatusConflict, models.APIResponse{Success: false, Error: "Cannot delete the last administrator"})
			return
		}
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to delete user",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    "User deleted successfully",
	})
}

// ============================================
// ADMIN - TUNNEL MANAGEMENT
// ============================================

func (h *Handler) GetAllTunnels(c *gin.Context) {
	tunnels, err := h.db.GetAllTunnels()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch tunnels",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    tunnels,
	})
}

func (h *Handler) DeleteTunnelByAdmin(c *gin.Context) {
	tunnelID := c.Param("id")

	if err := h.db.DeleteTunnelByAdmin(tunnelID); err != nil {
		if errors.Is(err, database.ErrTunnelNotFound) {
			c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Tunnel not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to delete tunnel",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    "Tunnel deleted successfully",
	})
}

// ============================================
// ADMIN - SYSTEM STATS
// ============================================

func (h *Handler) GetSystemStats(c *gin.Context) {
	dbStats, err := h.db.GetDatabaseStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to get stats",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    dbStats,
	})
}

// ============================================
// TUNNEL HANDLERS (User)
// ============================================

func (h *Handler) GetTunnels(c *gin.Context) {
	userID := c.GetString("user_id")

	tunnels, err := h.db.GetTunnelsByUserID(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch tunnels",
		})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data:    tunnels,
	})
}

func (h *Handler) GetMetrics(c *gin.Context) {
	metrics, err := h.db.GetMetrics()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{
			Success: false,
			Error:   "Failed to fetch metrics",
		})
		return
	}

	uptime := time.Since(startTime)

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data: map[string]interface{}{
			"active_tunnels":    metrics.ActiveTunnels,
			"total_connections": metrics.TotalConnections,
			"total_bytes_up":    metrics.TotalBytesUp,
			"total_bytes_down":  metrics.TotalBytesDown,
			"active_users":      metrics.ActiveUsers,
			"uptime_seconds":    uptime.Seconds(),
			"uptime_formatted":  uptime.String(),
		},
	})
}

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data: map[string]interface{}{
			"status": "healthy",
			"uptime": time.Since(startTime).String(),
		},
	})
}

// ============================================
// WEBSOCKET
// ============================================

var upgrader = websocket.Upgrader{
	HandshakeTimeout: 10 * time.Second,
}

func (h *Handler) HandleWebSocket(c *gin.Context) {
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}
	defer conn.Close()
	conn.SetReadLimit(1024)
	_ = conn.SetReadDeadline(time.Now().Add(75 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(75 * time.Second)) })
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	// Send updates every 5 seconds
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-done:
			return
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
				return
			}
		case <-ticker.C:
			metrics, err := h.db.GetMetrics()
			if err != nil {
				continue
			}

			if err := conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
				return
			}
			if err := conn.WriteJSON(metrics); err != nil {
				return
			}
		}
	}
}

// bcrypt accepts at most 72 bytes. Validate before hashing so a long password
// cannot silently fail after consuming a password-reset link.
func ValidPassword(password string) bool {
	return utf8.ValidString(password) && utf8.RuneCountInString(password) >= 8 && len(password) <= 72
}

func validUsername(username string) bool {
	if len(username) < 3 || len(username) > 50 {
		return false
	}
	for _, c := range username {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// #nosec G101 -- timing-only bcrypt work for unknown users; never an accepted account credential.
const dummyPasswordHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
