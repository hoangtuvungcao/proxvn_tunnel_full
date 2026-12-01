package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	captchaAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	captchaLength   = 6
	captchaTTL      = 5 * time.Minute
	maxCaptchaUsed  = 10000
)

type captchaGate struct {
	key  []byte
	mu   sync.Mutex
	used map[string]int64
}

func newCaptchaGate(secret string) *captchaGate {
	k := sha256.Sum256([]byte("proxvn-captcha:" + secret))
	return &captchaGate{
		key:  k[:],
		used: make(map[string]int64),
	}
}

func randIndex(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

func (g *captchaGate) issue(ip string) (token string, svgDataURI string, err error) {
	var code [captchaLength]byte
	for i := range code {
		code[i] = captchaAlphabet[randIndex(len(captchaAlphabet))]
	}
	var idRaw [12]byte
	if _, err := rand.Read(idRaw[:]); err != nil {
		return "", "", err
	}
	id := hex.EncodeToString(idRaw[:])
	exp := time.Now().Add(captchaTTL).Unix()
	answer := string(code[:])

	payload := id + ":" + answer + ":" + strconv.FormatInt(exp, 10)
	sig := g.sign(payload, ip)
	rawToken := base64.RawURLEncoding.EncodeToString([]byte(payload + ":" + sig))

	svg := renderCaptchaSVG(answer)
	uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
	return rawToken, uri, nil
}

func (g *captchaGate) sign(payload, ip string) string {
	m := hmac.New(sha256.New, g.key)
	m.Write([]byte(payload))
	m.Write([]byte{0})
	m.Write([]byte(ip))
	return hex.EncodeToString(m.Sum(nil))
}

// verify checks the signed CAPTCHA token, binds it to the visitor IP, and
// consumes the token ID on first attempt to prevent replay or brute force.
func (g *captchaGate) verify(token, answer, ip string) bool {
	if token == "" || answer == "" {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(token))
	if err != nil {
		return false
	}
	parts := strings.Split(string(raw), ":")
	if len(parts) != 4 {
		return false
	}
	id, expected, expStr, sig := parts[0], parts[1], parts[2], parts[3]
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || id == "" || len(expected) != captchaLength {
		return false
	}
	now := time.Now().Unix()
	if now > exp {
		return false
	}
	wantSig := g.sign(id+":"+expected+":"+expStr, ip)
	if subtle.ConstantTimeCompare([]byte(sig), []byte(wantSig)) != 1 {
		return false
	}
	if !g.consume(id, exp, now) {
		return false
	}
	got := strings.ToUpper(strings.TrimSpace(answer))
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func (g *captchaGate) consume(id string, exp, now int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.used) >= maxCaptchaUsed {
		for k, v := range g.used {
			if v < now {
				delete(g.used, k)
			}
		}
		if len(g.used) >= maxCaptchaUsed {
			clear(g.used)
		}
	}
	if _, seen := g.used[id]; seen {
		return false
	}
	g.used[id] = exp
	return true
}

func renderCaptchaSVG(code string) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="180" height="52" viewBox="0 0 180 52">`)
	b.WriteString(`<rect width="180" height="52" rx="8" fill="#f3f3f3"/>`)
	// Noise lines to defeat naive OCR without hurting human readability.
	for i := 0; i < 5; i++ {
		x1 := randIndex(30)
		y1 := 6 + randIndex(40)
		x2 := 150 + randIndex(30)
		y2 := 6 + randIndex(40)
		cx := 50 + randIndex(80)
		cy := 4 + randIndex(44)
		fmt.Fprintf(&b, `<path d="M%d %d Q%d %d %d %d" fill="none" stroke="#bdbdbd" stroke-width="1.3"/>`, x1, y1, cx, cy, x2, y2)
	}
	for i := 0; i < 18; i++ {
		cx := 6 + randIndex(168)
		cy := 6 + randIndex(40)
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="1.1" fill="#a3a3a3"/>`, cx, cy)
	}
	for i := 0; i < len(code); i++ {
		x := 20 + i*25 + randIndex(5) - 2
		y := 33 + randIndex(7) - 3
		angle := randIndex(31) - 15
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-family="ui-monospace,Menlo,Consolas,monospace" font-size="24" font-weight="800" fill="#171717" transform="rotate(%d %d %d)">%c</text>`,
			x, y, angle, x, y, code[i])
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func (g *captchaGate) handleIssue(c *gin.Context) {
	token, uri, err := g.issue(c.ClientIP())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Không tạo được CAPTCHA"})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{"token": token, "image": uri}})
}

// middleware enforces CAPTCHA verification on JSON registration requests while
// preserving the request body for the downstream handler.
func (g *captchaGate) middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxAuthRequestBytes+1))
		if err != nil || len(body) > maxAuthRequestBytes {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"success": false, "error": "Yêu cầu quá lớn"})
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))

		var req struct {
			Token  string `json:"captcha_token"`
			Answer string `json:"captcha_answer"`
		}
		_ = json.Unmarshal(body, &req)
		if !g.verify(req.Token, req.Answer, c.ClientIP()) {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"success": false,
				"error":   "Mã xác nhận CAPTCHA không đúng hoặc đã hết hạn",
				"code":    "invalid_captcha",
			})
			return
		}
		c.Next()
	}
}
