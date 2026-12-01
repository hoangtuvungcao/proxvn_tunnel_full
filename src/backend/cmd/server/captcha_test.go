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
	token, uri, err := gate.issue("203.0.113.10")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !strings.HasPrefix(uri, "data:image/svg+xml;base64,") {
		t.Fatalf("unexpected svg data uri: %q", uri)
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	parts := strings.Split(string(raw), ":")
	if len(parts) != 4 {
		t.Fatalf("unexpected token parts: %d", len(parts))
	}
	answer := parts[1]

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
	token, _, err := gate.issue("198.51.100.5")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(token)
	answer := strings.Split(string(raw), ":")[1]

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
	token2, _, _ := gate.issue("198.51.100.5")
	raw2, _ := base64.RawURLEncoding.DecodeString(token2)
	answer2 := strings.Split(string(raw2), ":")[1]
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
