package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"proxvn/backend/internal/database"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxBlogContentBytes = 256 << 10

var blogSlugRE = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type blogPostRequest struct {
	Language    string `json:"language"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Content     string `json:"content"`
	Format      string `json:"format"`
	Status      string `json:"status"`
	Author      string `json:"author"`
}

func decodeBlogRequest(c *gin.Context) (blogPostRequest, bool) {
	var body blogPostRequest
	// A JSON-escaped Unicode character can take six bytes in the request.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Nội dung yêu cầu quá lớn"})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Dữ liệu JSON không hợp lệ hoặc có trường không được hỗ trợ"})
		}
		return body, false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Yêu cầu phải chứa đúng một đối tượng JSON"})
		return body, false
	}
	return body, true
}

func validatedBlogPost(c *gin.Context, body blogPostRequest, preview bool) (*database.BlogPost, bool) {
	post := &database.BlogPost{
		Language: strings.TrimSpace(body.Language), Slug: strings.TrimSpace(body.Slug),
		Title: strings.TrimSpace(body.Title), Description: strings.TrimSpace(body.Description),
		Content: strings.TrimSpace(body.Content), Format: strings.TrimSpace(body.Format),
		Status: strings.TrimSpace(body.Status), Author: strings.TrimSpace(body.Author),
	}
	if post.Format == "" {
		post.Format = "markdown"
	}
	if post.Status == "" {
		post.Status = "draft"
	}
	if post.Author == "" {
		post.Author = "ProxVN"
	}
	fail := func(field, message string) (*database.BlogPost, bool) {
		c.JSON(http.StatusBadRequest, gin.H{"error": message, "field": field})
		return nil, false
	}
	if post.Format != "markdown" && post.Format != "html" {
		return fail("format", "Định dạng phải là markdown hoặc html")
	}
	if post.Content == "" || len(post.Content) > maxBlogContentBytes {
		return fail("content", "Nội dung bài viết không được để trống và tối đa 256 KiB")
	}
	if preview {
		return post, true
	}
	if post.Language != "vi" && post.Language != "en" {
		return fail("language", "Ngôn ngữ phải là vi hoặc en")
	}
	if len(post.Slug) > 120 || !blogSlugRE.MatchString(post.Slug) {
		return fail("slug", "Đường dẫn tối đa 120 ký tự, chỉ gồm a-z, 0-9 và dấu gạch ngang giữa các từ")
	}
	if post.Slug == "index" {
		return fail("slug", "Đường dẫn index được dành cho trang danh sách bài viết")
	}
	if length := utf8.RuneCountInString(post.Title); length == 0 || length > 180 {
		return fail("title", "Tiêu đề cần có từ 1 đến 180 ký tự")
	}
	if length := utf8.RuneCountInString(post.Description); length == 0 || length > 320 {
		return fail("description", "Mô tả cần có từ 1 đến 320 ký tự")
	}
	if utf8.RuneCountInString(post.Author) > 120 {
		return fail("author", "Tên tác giả tối đa 120 ký tự")
	}
	if post.Status != "draft" && post.Status != "published" {
		return fail("status", "Trạng thái phải là draft hoặc published")
	}
	return post, true
}

func blogPostID(c *gin.Context) (string, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || id == uuid.Nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Mã bài viết không hợp lệ"})
		return "", false
	}
	return database.NormID(id.String()), true
}

func blogAPIError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, database.ErrBlogPostNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Không tìm thấy bài viết"})
	case errors.Is(err, database.ErrBlogSlugConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "Đường dẫn đã được dùng cho ngôn ngữ này, kể cả bài đã xóa; hãy chọn đường dẫn khác", "field": "slug"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Chưa lưu hoặc tải được bài viết, vui lòng thử lại"})
	}
}

// registerAdminBlogRoutes must be mounted beneath the authenticated admin group.
func (s *server) registerAdminBlogRoutes(g *gin.RouterGroup) {
	g.GET("/posts", func(c *gin.Context) {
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
			posts, total, err := s.db.ListAdminBlogPostSummariesPage(c.Query("status"), c.Query("language"), c.Query("q"), limit, (page-1)*limit)
			if err != nil {
				blogAPIError(c, err)
				return
			}
			totalPages := (total + limit - 1) / limit
			if totalPages < 1 {
				totalPages = 1
			}
			c.JSON(http.StatusOK, gin.H{"posts": posts, "total": total, "page": page, "limit": limit, "total_pages": totalPages})
			return
		}
		posts, err := s.db.ListBlogPostSummaries(true)
		if err != nil {
			blogAPIError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"posts": posts})
	})
	g.GET("/posts/:id", func(c *gin.Context) {
		id, ok := blogPostID(c)
		if !ok {
			return
		}
		post, err := s.db.GetBlogPost(id)
		if err != nil {
			blogAPIError(c, err)
			return
		}
		c.JSON(http.StatusOK, post)
	})
	g.POST("/posts/preview", func(c *gin.Context) {
		body, ok := decodeBlogRequest(c)
		if !ok {
			return
		}
		post, ok := validatedBlogPost(c, body, true)
		if !ok {
			return
		}
		// Imported articles retain domain placeholders in storage. Preview the
		// same configured content readers receive, without publishing the draft.
		var html string
		var err error
		if s.static != nil {
			html, err = s.static.blogPostHTML(*post)
		} else {
			html, err = renderBlogContent(*post)
		}
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Không thể tạo bản xem trước từ nội dung này", "field": "content"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"html": html})
	})
	save := func(c *gin.Context, create bool) {
		body, ok := decodeBlogRequest(c)
		if !ok {
			return
		}
		post, ok := validatedBlogPost(c, body, false)
		if !ok {
			return
		}
		if _, err := renderBlogContent(*post); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Nội dung bài viết không hợp lệ", "field": "content"})
			return
		}
		var err error
		status := http.StatusCreated
		if create {
			err = s.db.CreateBlogPost(post)
		} else {
			var valid bool
			post.ID, valid = blogPostID(c)
			if !valid {
				return
			}
			err = s.db.UpdateBlogPost(post)
			status = http.StatusOK
		}
		if err != nil {
			blogAPIError(c, err)
			return
		}
		siteGeneration.Add(1)
		c.JSON(status, post)
	}
	g.POST("/posts", func(c *gin.Context) { save(c, true) })
	g.PUT("/posts/:id", func(c *gin.Context) { save(c, false) })
	g.DELETE("/posts/:id", func(c *gin.Context) {
		id, ok := blogPostID(c)
		if !ok {
			return
		}
		if err := s.db.DeleteBlogPost(id); err != nil {
			blogAPIError(c, err)
			return
		}
		siteGeneration.Add(1)
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
}
