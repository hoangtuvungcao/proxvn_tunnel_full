package main

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/config"
)

func TestServerHealthWaitsUntilRequiredListenersAreReady(t *testing.T) {
	gin.SetMode(gin.TestMode)
	srv := &server{updateReadiness: &serverUpdateReadiness{requireHTTPS: true, requirePlainHTTP: true}}
	router := gin.New()
	router.GET("/health", srv.serveHealth)

	request := httptest.NewRequest("GET", "/health", nil)
	request.RemoteAddr = "127.0.0.1:34567"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 503 {
		t.Fatalf("health status before listeners bind = %d, want 503", response.Code)
	}

	srv.updateReadiness.udp.Store(true)
	srv.updateReadiness.tunnel.Store(true)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 503 {
		t.Fatalf("health status without required HTTPS listener = %d, want 503", response.Code)
	}

	srv.updateReadiness.https.Store(true)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 503 {
		t.Fatalf("health status without required plain HTTP listener = %d, want 503", response.Code)
	}

	srv.updateReadiness.plainHTTP.Store(true)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("health status after listeners bind = %d, want 200", response.Code)
	}
}

func TestServerUpdateReadinessIncludesOnlyConfiguredHTTPListeners(t *testing.T) {
	for _, tt := range []struct {
		domain, plain string
		https, http   bool
	}{
		{"", ":80", false, false},
		{"example.test", "", true, false},
		{"example.test", "off", true, false},
		{"example.test", "0", true, false},
		{"example.test", " :80 ", true, true},
	} {
		r := newServerUpdateReadiness(&config.Config{Server: config.ServerConfig{HTTPDomain: tt.domain, HTTPPlainAddr: tt.plain}})
		if r.requireHTTPS != tt.https || r.requirePlainHTTP != tt.http {
			t.Errorf("domain=%q plain=%q: HTTPS=%v HTTP=%v, want %v/%v", tt.domain, tt.plain, r.requireHTTPS, r.requirePlainHTTP, tt.https, tt.http)
		}
	}
}
