package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCaptchaIssueVerifyAndSingleUse(t *testing.T) {
	gate := newCaptchaGate("test-secret-key")
	_, uri, err := gate.issue("203.0.113.10")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !strings.HasPrefix(uri, "data:image/svg+xml;base64,") {
		t.Fatalf("unexpected svg data uri: %q", uri)
	}
	token, answer, err := gate.issueCode("203.0.113.10")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	if strings.Contains(string(raw), answer) {
		t.Fatal("the token must not carry the answer")
	}

	if gate.verify(token, answer, "203.0.113.99") {
		t.Fatal("captcha verified for a different IP")
	}
	if !gate.verify(token, strings.ToLower(answer), "203.0.113.10") {
		t.Fatal("captcha failed for valid lowercase answer and matching IP")
	}
	if gate.verify(token, answer, "203.0.113.10") {
		t.Fatal("captcha token was reusable")
	}
}

func TestCaptchaMiddlewarePreservesBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	gate := newCaptchaGate("test-secret-key")
	token, answer, err := gate.issueCode("198.51.100.5")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	r := gin.New()
	r.POST("/register", gate.middleware(), func(c *gin.Context) {
		var body map[string]any
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, body)
	})

	badReq := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"username":"alice","captcha_token":"`+token+`","captcha_answer":"WRONG1"}`))
	badReq.RemoteAddr = "198.51.100.5:12345"
	badW := httptest.NewRecorder()
	r.ServeHTTP(badW, badReq)
	if badW.Code != http.StatusBadRequest {
		t.Fatalf("wrong captcha status = %d, want 400", badW.Code)
	}

	// Token is consumed after the failed attempt; issue a fresh one for success.
	token2, answer2, _ := gate.issueCode("198.51.100.5")
	_ = answer

	payload, _ := json.Marshal(map[string]string{
		"username":       "alice",
		"captcha_token":  token2,
		"captcha_answer": answer2,
	})
	okReq := httptest.NewRequest(http.MethodPost, "/register", bytes.NewReader(payload))
	okReq.RemoteAddr = "198.51.100.5:12345"
	okW := httptest.NewRecorder()
	r.ServeHTTP(okW, okReq)
	if okW.Code != http.StatusOK || !strings.Contains(okW.Body.String(), `"alice"`) {
		t.Fatalf("valid captcha status = %d body = %s", okW.Code, okW.Body.String())
	}
}

func TestCaptchaSVGHasNoText(t *testing.T) {
	for _, c := range []byte(captchaAlphabet) {
		if len(captchaGlyphs[c]) == 0 {
			t.Fatalf("no glyph for %q", c)
		}
	}
	svg := renderCaptchaSVG("ABC234")
	if strings.Contains(svg, "<text") || strings.Contains(svg, "ABC") {
		t.Fatal("the image must not contain the answer as text")
	}
}

func TestCaptchaWrongAnswerConsumesToken(t *testing.T) {
	gate := newCaptchaGate("k")
	token, answer, _ := gate.issueCode("192.0.2.1")
	if gate.verify(token, "ZZZZZZ", "192.0.2.1") && answer != "ZZZZZZ" {
		t.Fatal("wrong answer accepted")
	}
	if gate.verify(token, answer, "192.0.2.1") {
		t.Fatal("a token must not survive a wrong attempt")
	}
	if gate.verify("Zm9vOjE6Yjpj", "ABCDEF", "192.0.2.1") {
		t.Fatal("forged token accepted")
	}
}
