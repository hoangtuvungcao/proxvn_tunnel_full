package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"proxvn/backend/internal/auth"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/middleware"
	"proxvn/backend/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func blogTestRouter(t *testing.T) (*gin.Engine, *database.Database, *auth.AuthService, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := newConnectionTestDB(t)
	s := &server{db: db}
	authService := auth.NewAuthService("blog-api-test-secret", time.Hour)
	token := func(name, role string) string {
		user := &models.User{Username: name, Email: name + "@example.test", Password: "hash", Role: role, EmailVerified: true}
		if err := db.CreateUser(user); err != nil {
			t.Fatal(err)
		}
		token, err := authService.GenerateToken(user)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	adminToken, userToken := token("blog-admin", "admin"), token("blog-user", "user")
	router := gin.New()
	admin := router.Group("/api/admin")
	admin.Use(middleware.AuthMiddleware(authService, db), middleware.AdminMiddleware())
	s.registerAdminBlogRoutes(admin)
	return router, db, authService, adminToken, userToken
}

func blogRequest(router http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func blogPayload(status string) string {
	return `{"language":"vi","slug":"bai-viet-moi","title":"Bài viết mới","description":"Mô tả bài viết","content":"# Xin chào\n\nNội dung **quan trọng**.","format":"markdown","status":"` + status + `"}`
}

func TestAdminBlogCRUDAndFreshAuthorization(t *testing.T) {
	router, db, authService, adminToken, userToken := blogTestRouter(t)
	for _, tc := range []struct {
		token string
		want  int
	}{{"", http.StatusUnauthorized}, {userToken, http.StatusForbidden}} {
		w := blogRequest(router, http.MethodPost, "/api/admin/posts", tc.token, blogPayload("draft"))
		if w.Code != tc.want {
			t.Fatalf("unauthorized creation: status=%d, want=%d, body=%s", w.Code, tc.want, w.Body)
		}
	}
	w := blogRequest(router, http.MethodPost, "/api/admin/posts", adminToken, blogPayload("draft"))
	if w.Code != http.StatusCreated {
		t.Fatalf("create: status=%d body=%s", w.Code, w.Body)
	}
	var post database.BlogPost
	if err := json.Unmarshal(w.Body.Bytes(), &post); err != nil || post.ID == "" || post.PublishedAt != nil {
		t.Fatalf("created post: %+v, %v", post, err)
	}
	path := "/api/admin/posts/" + post.ID
	w = blogRequest(router, http.MethodPut, path, adminToken, blogPayload("published"))
	if w.Code != http.StatusOK {
		t.Fatalf("publish: status=%d body=%s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &post); err != nil || post.PublishedAt == nil {
		t.Fatalf("published post: %+v, %v", post, err)
	}
	w = blogRequest(router, http.MethodPost, "/api/admin/posts", adminToken, blogPayload("draft"))
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate slug: status=%d body=%s", w.Code, w.Body)
	}
	w = blogRequest(router, http.MethodGet, path, adminToken, "")
	var loaded database.BlogPost
	if err := json.Unmarshal(w.Body.Bytes(), &loaded); w.Code != http.StatusOK || err != nil || loaded.ID != post.ID || loaded.Content != post.Content {
		t.Fatalf("load: status=%d body=%s", w.Code, w.Body)
	}
	w = blogRequest(router, http.MethodDelete, path, adminToken, "")
	if w.Code != http.StatusOK {
		t.Fatalf("delete: status=%d body=%s", w.Code, w.Body)
	}
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		w = blogRequest(router, method, path, adminToken, blogPayload("draft"))
		if w.Code != http.StatusNotFound {
			t.Fatalf("deleted %s: status=%d body=%s", method, w.Code, w.Body)
		}
	}
	w = blogRequest(router, http.MethodGet, "/api/admin/posts", adminToken, "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"posts":[]}` {
		t.Fatalf("empty list: status=%d body=%s", w.Code, w.Body)
	}
	claims, err := authService.ValidateToken(adminToken)
	if err != nil {
		t.Fatal(err)
	}
	// Add a second administrator so the last-admin protection permits demotion.
	if err := db.CreateUser(&models.User{Username: "other-admin", Email: "other-admin@example.test", Password: "hash", Role: "admin"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetUserRole(claims.UserID, "user"); err != nil {
		t.Fatal(err)
	}
	w = blogRequest(router, http.MethodPost, "/api/admin/posts", adminToken, blogPayload("draft"))
	if w.Code != http.StatusForbidden {
		t.Fatalf("stale admin token can create: status=%d body=%s", w.Code, w.Body)
	}
}

func TestAdminBlogRejectsInvalidPayloadsAndPreviewsSanitizedHTML(t *testing.T) {
	router, _, _, token, _ := blogTestRouter(t)
	for _, body := range []string{
		`{`, blogPayload("draft") + ` {}`, strings.Replace(blogPayload("draft"), `"vi"`, `"fr"`, 1),
		strings.Replace(blogPayload("draft"), `bai-viet-moi`, `../secret`, 1),
		strings.Replace(blogPayload("draft"), `bai-viet-moi`, `index`, 1),
		strings.Replace(blogPayload("draft"), `"title":"Bài viết mới"`, `"title":" "`, 1),
		strings.Replace(blogPayload("draft"), `"description":"Mô tả bài viết"`, `"description":""`, 1),
		strings.Replace(blogPayload("draft"), `"markdown"`, `"javascript"`, 1),
		blogPayload("scheduled"), strings.Replace(blogPayload("draft"), `"status":"draft"`, `"id":"injected"`, 1),
	} {
		w := blogRequest(router, http.MethodPost, "/api/admin/posts", token, body)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid payload accepted: status=%d body=%s request=%s", w.Code, w.Body, body)
		}
	}
	for _, id := range []string{"malformed", uuid.Nil.String()} {
		w := blogRequest(router, http.MethodGet, "/api/admin/posts/"+id, token, "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid ID: status=%d body=%s", w.Code, w.Body)
		}
	}
	body, _ := json.Marshal(map[string]string{"content": strings.Repeat("x", maxBlogContentBytes+1)})
	w := blogRequest(router, http.MethodPost, "/api/admin/posts/preview", token, string(body))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("oversize content: status=%d body=%s", w.Code, w.Body)
	}
	w = blogRequest(router, http.MethodPost, "/api/admin/posts/preview", token, `{"format":"html","content":"<h2>Xin chào</h2><script>alert(1)</script><a href='javascript:alert(1)'>link</a>"}`)
	var preview struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || w.Code != http.StatusOK || !strings.Contains(preview.HTML, "Xin chào") || strings.Contains(preview.HTML, "<script") || strings.Contains(preview.HTML, "javascript:") {
		t.Fatalf("unsafe preview: status=%d body=%s err=%v", w.Code, w.Body, err)
	}
}
