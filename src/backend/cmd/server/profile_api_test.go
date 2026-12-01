package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"proxvn/backend/internal/database"
	"proxvn/backend/internal/models"
)

func TestProfileRoutesUpdateAvatarAndExportOwnData(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "profile-api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	user := &models.User{Username: "profile-user", Email: "profile@example.test", Password: "hash", APIKey: database.NewAPIKey()}
	if err := db.CreateUser(user); err != nil {
		t.Fatal(err)
	}
	s := &server{db: db}
	router := gin.New()
	group := router.Group("/api", func(c *gin.Context) {
		c.Set("user_id", user.ID.String())
		c.Next()
	})
	s.registerProfileRoutes(group)

	request := httptest.NewRequest(http.MethodPut, "/api/profile/display-name", bytes.NewBufferString(`{"display_name":"  Alice  "}`))
	request.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, request)
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte(`"display_name":"Alice"`)) {
		t.Fatalf("display name update: %d %s", w.Code, w.Body.String())
	}

	var imageBody bytes.Buffer
	pngImage := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			pngImage.Set(x, y, color.RGBA{R: 20, G: 40, B: 60, A: 255})
		}
	}
	if err := png.Encode(&imageBody, pngImage); err != nil {
		t.Fatal(err)
	}
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	part, err := mw.CreateFormFile("avatar", "avatar.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(imageBody.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	request = httptest.NewRequest(http.MethodPost, "/api/profile/avatar", &form)
	request.Header.Set("Content-Type", mw.FormDataContentType())
	w = httptest.NewRecorder()
	router.ServeHTTP(w, request)
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte(`/api/profile/avatar`)) {
		t.Fatalf("avatar upload: %d %s", w.Code, w.Body.String())
	}

	request = httptest.NewRequest(http.MethodGet, "/api/profile/avatar", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, request)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" || len(w.Body.Bytes()) == 0 {
		t.Fatalf("avatar download: %d %q (%d bytes)", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
	}

	request = httptest.NewRequest(http.MethodGet, "/api/profile/export", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, request)
	var exported struct {
		Success bool `json:"success"`
		Data    struct {
			Account struct {
				DisplayName     string `json:"display_name"`
				AvatarAvailable bool   `json:"avatar_available"`
			} `json:"account"`
		} `json:"data"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &exported) != nil || !exported.Success || exported.Data.Account.DisplayName != "Alice" || !exported.Data.Account.AvatarAvailable {
		t.Fatalf("profile export: %d %s", w.Code, w.Body.String())
	}
}

func TestProfileAvatarIsOwnerScoped(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "profile-avatar-owner.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	owner := &models.User{Username: "avatar-owner", Email: "owner@example.test", Password: "hash"}
	other := &models.User{Username: "avatar-other", Email: "other@example.test", Password: "hash"}
	for _, user := range []*models.User{owner, other} {
		if err := db.CreateUser(user); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetUserAvatar(owner.ID.String(), []byte("jpeg")); err != nil {
		t.Fatal(err)
	}
	s := &server{db: db}
	router := gin.New()
	group := router.Group("/api", func(c *gin.Context) {
		c.Set("user_id", other.ID.String())
		c.Next()
	})
	s.registerProfileRoutes(group)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/profile/avatar", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("other account read avatar: %d %s", w.Code, w.Body.String())
	}
}
