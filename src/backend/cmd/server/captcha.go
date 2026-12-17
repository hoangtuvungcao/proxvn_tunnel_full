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
	"math"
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

// issue creates a challenge bound to the visitor IP. The token carries no
// answer: only an HMAC of it under the server key, so reading the token
// tells a bot nothing.
func (g *captchaGate) issue(ip string) (token string, svgDataURI string, err error) {
	token, answer, err := g.issueCode(ip)
	if err != nil {
		return "", "", err
	}
	svg := renderCaptchaSVG(answer)
	return token, "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg)), nil
}

func (g *captchaGate) issueCode(ip string) (token, answer string, err error) {
	var code [captchaLength]byte
	for i := range code {
		code[i] = captchaAlphabet[randIndex(len(captchaAlphabet))]
	}
	var idRaw [12]byte
	if _, err := rand.Read(idRaw[:]); err != nil {
		return "", "", err
	}
	id := hex.EncodeToString(idRaw[:])
	exp := strconv.FormatInt(time.Now().Add(captchaTTL).Unix(), 10)
	answer = string(code[:])
	raw := id + ":" + exp + ":" + g.mac("tok", id, exp, ip) + ":" + g.mac("ans", id, answer)
	return base64.RawURLEncoding.EncodeToString([]byte(raw)), answer, nil
}

func (g *captchaGate) mac(parts ...string) string {
	m := hmac.New(sha256.New, g.key)
	for _, p := range parts {
		m.Write([]byte(p))
		m.Write([]byte{0})
	}
	return hex.EncodeToString(m.Sum(nil))
}

// verify checks the signed CAPTCHA token, binds it to the visitor IP, and
// consumes the token ID on the first attempt, right or wrong, so a token
// cannot be replayed or brute-forced.
func (g *captchaGate) verify(token, answer, ip string) bool {
	if token == "" || answer == "" || len(token) > 512 {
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
	id, expStr, tokMAC, ansMAC := parts[0], parts[1], parts[2], parts[3]
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || id == "" {
		return false
	}
	now := time.Now().Unix()
	if now > exp {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(tokMAC), []byte(g.mac("tok", id, expStr, ip))) != 1 {
		return false
	}
	if !g.consume(id, exp, now) {
		return false
	}
	got := strings.ToUpper(strings.TrimSpace(answer))
	if len(got) != captchaLength {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(ansMAC), []byte(g.mac("ans", id, got))) == 1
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

// captchaGlyphs: each character as strokes on a 4x6 grid. The image is
// drawn from these with random rotation, scale and per-point jitter, so
// the SVG holds no text a bot could read back.
var captchaGlyphs = map[byte][][]float64{
	'A': {{0, 6, 2, 0, 4, 6}, {1, 3.6, 3, 3.6}},
	'B': {{0, 0, 0, 6, 3, 6, 4, 5, 4, 4, 3, 3, 0, 3}, {0, 0, 3, 0, 4, 1, 4, 2, 3, 3}},
	'C': {{4, 1, 3, 0, 1, 0, 0, 1, 0, 5, 1, 6, 3, 6, 4, 5}},
	'D': {{0, 0, 0, 6, 2.5, 6, 4, 4.5, 4, 1.5, 2.5, 0, 0, 0}},
	'E': {{4, 0, 0, 0, 0, 6, 4, 6}, {0, 3, 3, 3}},
	'F': {{4, 0, 0, 0, 0, 6}, {0, 3, 3, 3}},
	'G': {{4, 1, 3, 0, 1, 0, 0, 1, 0, 5, 1, 6, 3, 6, 4, 5, 4, 3, 2, 3}},
	'H': {{0, 0, 0, 6}, {4, 0, 4, 6}, {0, 3, 4, 3}},
	'J': {{1, 0, 4, 0}, {3, 0, 3, 5, 2, 6, 1, 6, 0, 5}},
	'K': {{0, 0, 0, 6}, {4, 0, 0, 3.6}, {1.3, 2.7, 4, 6}},
	'L': {{0, 0, 0, 6, 4, 6}},
	'M': {{0, 6, 0, 0, 2, 3, 4, 0, 4, 6}},
	'N': {{0, 6, 0, 0, 4, 6, 4, 0}},
	'P': {{0, 6, 0, 0, 3, 0, 4, 1, 4, 2, 3, 3, 0, 3}},
	'Q': {{1, 0, 3, 0, 4, 1, 4, 5, 3, 6, 1, 6, 0, 5, 0, 1, 1, 0}, {2.5, 4.5, 4.2, 6.4}},
	'R': {{0, 6, 0, 0, 3, 0, 4, 1, 4, 2, 3, 3, 0, 3}, {2, 3, 4, 6}},
	'S': {{4, 1, 3, 0, 1, 0, 0, 1, 0, 2, 1, 3, 3, 3, 4, 4, 4, 5, 3, 6, 1, 6, 0, 5}},
	'T': {{0, 0, 4, 0}, {2, 0, 2, 6}},
	'U': {{0, 0, 0, 5, 1, 6, 3, 6, 4, 5, 4, 0}},
	'V': {{0, 0, 2, 6, 4, 0}},
	'W': {{0, 0, 1, 6, 2, 2.5, 3, 6, 4, 0}},
	'X': {{0, 0, 4, 6}, {4, 0, 0, 6}},
	'Y': {{0, 0, 2, 3, 4, 0}, {2, 3, 2, 6}},
	'Z': {{0, 0, 4, 0, 0, 6, 4, 6}},
	'2': {{0, 1, 1, 0, 3, 0, 4, 1, 4, 2, 0, 6, 4, 6}},
	'3': {{0, 1, 1, 0, 3, 0, 4, 1, 4, 2, 3, 3, 1.5, 3}, {3, 3, 4, 4, 4, 5, 3, 6, 1, 6, 0, 5}},
	'4': {{3, 6, 3, 0, 0, 4, 4, 4}},
	'5': {{4, 0, 0, 0, 0, 3, 3, 3, 4, 4, 4, 5, 3, 6, 1, 6, 0, 5}},
	'6': {{3.5, 0, 1.5, 0, 0, 2, 0, 5, 1, 6, 3, 6, 4, 5, 4, 4, 3, 3, 1, 3, 0, 4}},
	'7': {{0, 0, 4, 0, 1.5, 6}},
	'8': {{1, 3, 0, 2, 0, 1, 1, 0, 3, 0, 4, 1, 4, 2, 3, 3, 1, 3, 0, 4, 0, 5, 1, 6, 3, 6, 4, 5, 4, 4, 3, 3}},
	'9': {{4, 2, 3, 3, 1, 3, 0, 2, 0, 1, 1, 0, 3, 0, 4, 1, 4, 4, 2.5, 6, 0.5, 6}},
}

// jitter returns a random offset in [-r, r] with 0.1 px steps.
func jitter(r float64) float64 {
	n := int(r * 10)
	return float64(randIndex(2*n+1)-n) / 10
}

func renderCaptchaSVG(code string) string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="180" height="52" viewBox="0 0 180 52">`)
	b.WriteString(`<rect width="180" height="52" rx="8" fill="#f3f3f3"/>`)
	noise := func(stroke string, width float64) {
		x1, y1 := randIndex(30), 6+randIndex(40)
		x2, y2 := 150+randIndex(30), 6+randIndex(40)
		cx, cy := 50+randIndex(80), 4+randIndex(44)
		fmt.Fprintf(&b, `<path d="M%d %d Q%d %d %d %d" fill="none" stroke="%s" stroke-width="%.1f" stroke-linecap="round"/>`, x1, y1, cx, cy, x2, y2, stroke, width)
	}
	for i := 0; i < 5; i++ {
		noise("#bdbdbd", 1.3)
	}
	for i := 0; i < 18; i++ {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="1.1" fill="#a3a3a3"/>`, 6+randIndex(168), 6+randIndex(40))
	}
	for i := 0; i < len(code); i++ {
		strokes := captchaGlyphs[code[i]]
		cx := 24 + float64(i)*26.5 + jitter(2)
		cy := 26 + jitter(3)
		sx, sy := 4.1+jitter(0.5), 4.0+jitter(0.4)
		ang := float64(randIndex(31)-15) * math.Pi / 180
		sin, cos := math.Sin(ang), math.Cos(ang)
		b.WriteString(`<path fill="none" stroke="#171717" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" d="`)
		for _, st := range strokes {
			for k := 0; k+1 < len(st); k += 2 {
				x := (st[k]-2)*sx + jitter(0.7)
				y := (st[k+1]-3)*sy + jitter(0.7)
				px, py := cx+x*cos-y*sin, cy+x*sin+y*cos
				cmd := "L"
				if k == 0 {
					cmd = "M"
				}
				fmt.Fprintf(&b, "%s%.1f %.1f", cmd, px, py)
			}
		}
		b.WriteString(`"/>`)
	}
	noise("#525252", 1.4) // one darker line through the text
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
