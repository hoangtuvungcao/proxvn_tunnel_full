package database

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func sampleBlogPost(slug string) BlogPost {
	return BlogPost{Language: "vi", Slug: slug, Title: "Hướng dẫn ProxVN", Description: "Cách dùng ProxVN", Content: "# Hướng dẫn\n\nNội dung."}
}

func TestBlogPublicationLifecyclePersistsAndReservesDeletedSlugs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blog.db")
	db, err := NewDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	post := sampleBlogPost("bat-dau")
	if err := db.CreateBlogPost(&post); err != nil {
		t.Fatal(err)
	}
	if post.ID == "" || post.PublishedAt != nil || post.Format != "markdown" || post.Author != "ProxVN" {
		t.Fatalf("draft defaults: %+v", post)
	}
	public, err := db.ListBlogPosts(false)
	if err != nil || len(public) != 0 {
		t.Fatalf("draft appeared publicly: %+v, %v", public, err)
	}
	post.Status = "published"
	if err := db.UpdateBlogPost(&post); err != nil {
		t.Fatal(err)
	}
	if post.PublishedAt == nil {
		t.Fatal("first publication date missing")
	}
	firstPublished, created := *post.PublishedAt, post.CreatedAt
	public, err = db.ListBlogPosts(false)
	if err != nil || len(public) != 1 || public[0].ID != post.ID {
		t.Fatalf("published post missing: %+v, %v", public, err)
	}
	post.Status = "draft"
	post.PublishedAt = nil // Clients cannot reset the publication history.
	if err := db.UpdateBlogPost(&post); err != nil {
		t.Fatal(err)
	}
	post.Status, post.Title = "published", "Tiêu đề mới"
	if err := db.UpdateBlogPost(&post); err != nil {
		t.Fatal(err)
	}
	if post.PublishedAt == nil || !post.PublishedAt.Equal(firstPublished) || !post.CreatedAt.Equal(created) {
		t.Fatalf("publication history changed: %+v", post)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = NewDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := db.FindBlogPost("vi", post.Slug)
	if err != nil || stored.Title != post.Title || !stored.PublishedAt.Equal(firstPublished) {
		t.Fatalf("post did not survive restart: %+v, %v", stored, err)
	}
	if err := db.DeleteBlogPost(post.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetBlogPost(post.ID); !errors.Is(err, ErrBlogPostNotFound) {
		t.Fatalf("deleted post can be read: %v", err)
	}
	if err := db.UpdateBlogPost(&post); !errors.Is(err, ErrBlogPostNotFound) {
		t.Fatalf("deleted post can be edited: %v", err)
	}
	if err := db.DeleteBlogPost(post.ID); !errors.Is(err, ErrBlogPostNotFound) {
		t.Fatalf("second deletion: %v", err)
	}
	replacement := sampleBlogPost(post.Slug)
	if err := db.CreateBlogPost(&replacement); !errors.Is(err, ErrBlogSlugConflict) {
		t.Fatalf("deleted slug reused: %v", err)
	}
	posts, err := db.ListBlogPosts(true)
	if err != nil || len(posts) != 0 {
		t.Fatalf("deleted post in admin list: %+v, %v", posts, err)
	}
}

func TestBlogImportRunsOnceAndCannotRestoreDeletedOrEditedArticles(t *testing.T) {
	db := testDatabase(t)
	seed := sampleBlogPost("bai-co-san")
	seed.Status, seed.Format = "published", "html"
	seed.Content = "<p>Nội dung cũ</p>"
	seed.CreatedAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := db.ImportBlogPosts([]BlogPost{seed}); err != nil {
		t.Fatal(err)
	}
	stored, err := db.FindBlogPost(seed.Language, seed.Slug)
	if err != nil || stored.PublishedAt == nil || !stored.PublishedAt.Equal(seed.CreatedAt) {
		t.Fatalf("import history: %+v, %v", stored, err)
	}
	stored.Content = "<p>Đã sửa trong admin</p>"
	if err := db.UpdateBlogPost(stored); err != nil {
		t.Fatal(err)
	}
	if err := db.ImportBlogPosts([]BlogPost{seed, sampleBlogPost("bai-them-o-ban-build-moi")}); err != nil {
		t.Fatal(err)
	}
	posts, err := db.ListBlogPosts(true)
	if err != nil || len(posts) != 1 || posts[0].Content != stored.Content {
		t.Fatalf("repeat import overwrote stored content: %+v, %v", posts, err)
	}
	if err := db.DeleteBlogPost(stored.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.ImportBlogPosts([]BlogPost{seed}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.FindBlogPost(seed.Language, seed.Slug); !errors.Is(err, ErrBlogPostNotFound) {
		t.Fatalf("import restored deleted article: %v", err)
	}
}

func TestBlogImportRollbackAndLanguageSlugIdentity(t *testing.T) {
	db := testDatabase(t)
	valid := sampleBlogPost("same-slug")
	invalid := sampleBlogPost("invalid")
	invalid.Language = "fr"
	if err := db.ImportBlogPosts([]BlogPost{valid, invalid}); err == nil {
		t.Fatal("invalid import succeeded")
	}
	if posts, err := db.ListBlogPosts(true); err != nil || len(posts) != 0 {
		t.Fatalf("failed import partially committed: %+v, %v", posts, err)
	}
	english := valid
	english.Language = "en"
	if err := db.ImportBlogPosts([]BlogPost{valid, english}); err != nil {
		t.Fatalf("failed import left marker or language slug conflicted: %v", err)
	}
	posts, err := db.ListBlogPosts(true)
	if err != nil || len(posts) != 2 {
		t.Fatalf("parallel language posts: %+v, %v", posts, err)
	}
	conflict := sampleBlogPost("same-slug")
	if err := db.CreateBlogPost(&conflict); !errors.Is(err, ErrBlogSlugConflict) {
		t.Fatalf("duplicate slug: %v", err)
	}
}

func TestBlogSummariesPaginationAndRevisionTracking(t *testing.T) {
	db := testDatabase(t)
	rev0 := db.BlogRevision()
	for i := 0; i < 5; i++ {
		p := sampleBlogPost(fmt.Sprintf("post-%d", i))
		p.Status = "published"
		p.CreatedAt = time.Date(2026, 12, 1, 0, i, 0, 0, time.UTC)
		if err := db.CreateBlogPost(&p); err != nil {
			t.Fatal(err)
		}
	}
	draft := sampleBlogPost("secret-draft")
	draft.Status = "draft"
	if err := db.CreateBlogPost(&draft); err != nil {
		t.Fatal(err)
	}
	if db.BlogRevision() <= rev0 {
		t.Fatalf("expected BlogRevision to advance from %d, got %d", rev0, db.BlogRevision())
	}
	summaries, err := db.ListBlogPostSummaries(false)
	if err != nil || len(summaries) != 5 {
		t.Fatalf("summaries: len=%d err=%v", len(summaries), err)
	}
	for _, s := range summaries {
		if s.Content != "" || s.Title == "" {
			t.Fatalf("expected summary without body content: %+v", s)
		}
	}
	page1, total, err := db.ListPublishedBlogPage("vi", 2, 0)
	if err != nil || total != 5 || len(page1) != 2 {
		t.Fatalf("page1: len=%d total=%d err=%v", len(page1), total, err)
	}
	page3, total, err := db.ListPublishedBlogPage("vi", 2, 4)
	if err != nil || total != 5 || len(page3) != 1 || page3[0].Slug != "post-0" {
		t.Fatalf("page3: %+v total=%d err=%v", page3, total, err)
	}
	hasPub, err := db.HasPublishedBlogPost("vi", "post-2")
	if err != nil || !hasPub {
		t.Fatalf("HasPublishedBlogPost published: %v %v", hasPub, err)
	}
	hasDraft, err := db.HasPublishedBlogPost("vi", "secret-draft")
	if err != nil || hasDraft {
		t.Fatalf("HasPublishedBlogPost draft: %v %v", hasDraft, err)
	}
}
