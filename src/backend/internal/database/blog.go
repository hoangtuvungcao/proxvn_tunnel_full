package database

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// BlogPost is the source used by the editor, public HTML, feeds and sitemap.
// A deleted row remains as a tombstone so an old bundled article cannot return.
type BlogPost struct {
	ID          string     `json:"id"`
	Language    string     `json:"language"`
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Content     string     `json:"content"`
	Format      string     `json:"format"`
	Status      string     `json:"status"`
	Author      string     `json:"author"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	PublishedAt *time.Time `json:"published_at"`
}

var (
	ErrBlogPostNotFound = errors.New("blog post not found")
	ErrBlogSlugConflict = errors.New("blog slug is already reserved for this language")
)

const blogPostColumns = `id, language, slug, title, description, content, format, status, author, created_at, updated_at, published_at`
const blogPostSummaryColumns = `id, language, slug, title, description, '' AS content, format, status, author, created_at, updated_at, published_at`

// BlogRevision increments on every blog post write so HTTP caches can invalidate cheaply.
func (d *Database) BlogRevision() uint64 {
	if d == nil {
		return 0
	}
	return d.blogRevision.Load()
}

func scanBlogPost(row interface{ Scan(...any) error }) (*BlogPost, error) {
	post := &BlogPost{}
	var published sql.NullTime
	err := row.Scan(&post.ID, &post.Language, &post.Slug, &post.Title, &post.Description,
		&post.Content, &post.Format, &post.Status, &post.Author, &post.CreatedAt, &post.UpdatedAt, &published)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBlogPostNotFound
	}
	if err != nil {
		return nil, err
	}
	if published.Valid {
		post.PublishedAt = &published.Time
	}
	return post, nil
}

const (
	blogListFrom      = ` FROM blog_posts WHERE deleted_at IS NULL`
	blogListPublished = ` AND status = 'published'`
	blogListOrder     = ` ORDER BY COALESCE(published_at, created_at) DESC, id`
)

// Every listing query is a compile-time constant: no caller text reaches SQL.
// Keyed by {summary, includeDrafts}.
var blogListQueries = map[[2]bool]string{
	{false, false}: `SELECT ` + blogPostColumns + blogListFrom + blogListPublished + blogListOrder,
	{false, true}:  `SELECT ` + blogPostColumns + blogListFrom + blogListOrder,
	{true, false}:  `SELECT ` + blogPostSummaryColumns + blogListFrom + blogListPublished + blogListOrder,
	{true, true}:   `SELECT ` + blogPostSummaryColumns + blogListFrom + blogListOrder,
}

func (d *Database) listBlogPosts(summary, includeDrafts bool) ([]BlogPost, error) {
	rows, err := d.db.Query(blogListQueries[[2]bool{summary, includeDrafts}])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	posts := make([]BlogPost, 0)
	for rows.Next() {
		post, err := scanBlogPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, *post)
	}
	return posts, rows.Err()
}

// ListBlogPosts omits deleted posts. Public consumers must pass false.
func (d *Database) ListBlogPosts(includeDrafts bool) ([]BlogPost, error) {
	return d.listBlogPosts(false, includeDrafts)
}

// ListBlogPostSummaries omits article bodies so listings and sitemaps stay small.
func (d *Database) ListBlogPostSummaries(includeDrafts bool) ([]BlogPost, error) {
	return d.listBlogPosts(true, includeDrafts)
}

// ListPublishedBlogPosts returns up to limit published posts (including bodies) for one language.
func (d *Database) ListPublishedBlogPosts(language string, limit int) ([]BlogPost, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := d.db.Query(`SELECT `+blogPostColumns+` FROM blog_posts WHERE language = ? AND status = 'published' AND deleted_at IS NULL ORDER BY COALESCE(published_at, created_at) DESC, id LIMIT ?`, language, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	posts := make([]BlogPost, 0, limit)
	for rows.Next() {
		post, err := scanBlogPost(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, *post)
	}
	return posts, rows.Err()
}

func escapeLikePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.ToLower(strings.TrimSpace(q))) + "%"
}

// ListPublishedBlogPage returns one page of published article summaries plus total count for a language.
func (d *Database) ListPublishedBlogPage(language string, limit, offset int) ([]BlogPost, int, error) {
	return d.ListPublishedBlogPageFiltered(language, "", limit, offset)
}

// ListPublishedBlogPageFiltered filters published articles by optional keyword and returns one page plus total count.
func (d *Database) ListPublishedBlogPageFiltered(language, q string, limit, offset int) ([]BlogPost, int, error) {
	where := `language = ? AND status = 'published' AND deleted_at IS NULL`
	args := []any{language}
	if trimmed := strings.TrimSpace(q); trimmed != "" {
		like := escapeLikePattern(trimmed)
		where += ` AND (lower(title) LIKE ? ESCAPE '\' OR lower(description) LIKE ? ESCAPE '\' OR lower(slug) LIKE ? ESCAPE '\')`
		args = append(args, like, like, like)
	}
	var total int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM blog_posts WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || offset >= total || limit <= 0 {
		return []BlogPost{}, total, nil
	}
	pageArgs := append(args, limit, offset)
	rows, err := d.db.Query(`SELECT `+blogPostSummaryColumns+` FROM blog_posts WHERE `+where+` ORDER BY COALESCE(published_at, created_at) DESC, id LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	posts := make([]BlogPost, 0, limit)
	for rows.Next() {
		post, err := scanBlogPost(rows)
		if err != nil {
			return nil, 0, err
		}
		posts = append(posts, *post)
	}
	return posts, total, rows.Err()
}

// ListAdminBlogPostSummariesPage returns paginated article summaries for the admin console.
func (d *Database) ListAdminBlogPostSummariesPage(status, language, q string, limit, offset int) ([]BlogPost, int, error) {
	where := `deleted_at IS NULL`
	var args []any
	if status == "published" || status == "draft" {
		where += ` AND status = ?`
		args = append(args, status)
	}
	if language == "en" || language == "vi" {
		where += ` AND language = ?`
		args = append(args, language)
	}
	if trimmed := strings.TrimSpace(q); trimmed != "" {
		like := escapeLikePattern(trimmed)
		where += ` AND (lower(title) LIKE ? ESCAPE '\' OR lower(slug) LIKE ? ESCAPE '\' OR lower(description) LIKE ? ESCAPE '\' OR lower(author) LIKE ? ESCAPE '\')`
		args = append(args, like, like, like, like)
	}
	var total int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM blog_posts WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || offset >= total || limit <= 0 {
		return []BlogPost{}, total, nil
	}
	pageArgs := append(args, limit, offset)
	rows, err := d.db.Query(`SELECT `+blogPostSummaryColumns+` FROM blog_posts WHERE `+where+` ORDER BY COALESCE(published_at, created_at) DESC, id LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	posts := make([]BlogPost, 0, limit)
	for rows.Next() {
		post, err := scanBlogPost(rows)
		if err != nil {
			return nil, 0, err
		}
		posts = append(posts, *post)
	}
	return posts, total, rows.Err()
}

// HasPublishedBlogPost checks translation existence without reading article bodies.
func (d *Database) HasPublishedBlogPost(language, slug string) (bool, error) {
	var exists int
	err := d.db.QueryRow(`SELECT 1 FROM blog_posts WHERE language = ? AND slug = ? AND status = 'published' AND deleted_at IS NULL LIMIT 1`, language, slug).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (d *Database) GetBlogPost(id string) (*BlogPost, error) {
	return scanBlogPost(d.db.QueryRow(`SELECT `+blogPostColumns+` FROM blog_posts WHERE id = ? AND deleted_at IS NULL`, NormID(id)))
}

// FindBlogPost includes drafts for the editor; the public handler must check
// Status before serving a post or deciding whether a bundled route is hidden.
func (d *Database) FindBlogPost(language, slug string) (*BlogPost, error) {
	return scanBlogPost(d.db.QueryRow(`SELECT `+blogPostColumns+` FROM blog_posts WHERE language = ? AND slug = ? AND deleted_at IS NULL`, language, slug))
}

func prepareBlogPost(post *BlogPost) {
	now := time.Now().UTC()
	if post.ID == "" {
		post.ID = NormID(uuid.NewString())
	} else {
		post.ID = NormID(post.ID)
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
	if post.CreatedAt.IsZero() {
		post.CreatedAt = now
	}
	if post.UpdatedAt.IsZero() {
		post.UpdatedAt = post.CreatedAt
	}
	if post.Status == "published" && post.PublishedAt == nil {
		published := post.CreatedAt
		post.PublishedAt = &published
	}
}

const insertBlogPost = `INSERT INTO blog_posts (` + blogPostColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func blogPostArgs(post *BlogPost) []any {
	return []any{post.ID, post.Language, post.Slug, post.Title, post.Description, post.Content,
		post.Format, post.Status, post.Author, post.CreatedAt, post.UpdatedAt, post.PublishedAt}
}

func blogMutationError(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: blog_posts.language, blog_posts.slug") {
		return ErrBlogSlugConflict
	}
	return err
}

func (d *Database) CreateBlogPost(post *BlogPost) error {
	prepareBlogPost(post)
	_, err := d.db.Exec(insertBlogPost, blogPostArgs(post)...)
	if err == nil {
		d.blogRevision.Add(1)
	}
	return blogMutationError(err)
}

// UpdateBlogPost preserves the first publication date, including when an
// article is moved back to draft and later published again.
func (d *Database) UpdateBlogPost(post *BlogPost) error {
	now := time.Now().UTC()
	updated, err := scanBlogPost(d.db.QueryRow(`UPDATE blog_posts SET language = ?, slug = ?, title = ?, description = ?, content = ?,
		format = ?, status = ?, author = ?, updated_at = ?,
		published_at = CASE WHEN published_at IS NULL AND ? = 'published' THEN ? ELSE published_at END
		WHERE id = ? AND deleted_at IS NULL RETURNING `+blogPostColumns,
		post.Language, post.Slug, post.Title, post.Description, post.Content, post.Format, post.Status, post.Author,
		now, post.Status, now, NormID(post.ID)))
	if err != nil {
		return blogMutationError(err)
	}
	*post = *updated
	d.blogRevision.Add(1)
	return nil
}

func (d *Database) DeleteBlogPost(id string) error {
	now := time.Now().UTC()
	result, err := d.db.Exec(`UPDATE blog_posts SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, now, now, NormID(id))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrBlogPostNotFound
	}
	d.blogRevision.Add(1)
	return nil
}

// ImportBlogPosts imports bundled articles only once, in a single transaction.
// Existing slugs, including deleted articles, always retain the stored version.
func (d *Database) ImportBlogPosts(posts []BlogPost) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var marker string
	err = tx.QueryRow(`SELECT value FROM settings WHERE key = 'blog_imported_v1'`).Scan(&marker)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for _, post := range posts {
		prepareBlogPost(&post)
		if _, err := tx.Exec(insertBlogPost+` ON CONFLICT(language, slug) DO NOTHING`, blogPostArgs(&post)...); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('blog_imported_v1', 'true')`); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	d.blogRevision.Add(1)
	return nil
}
