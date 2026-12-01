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

// ListBlogPosts omits deleted posts. Public consumers must pass false.
func (d *Database) ListBlogPosts(includeDrafts bool) ([]BlogPost, error) {
	query := `SELECT ` + blogPostColumns + ` FROM blog_posts WHERE deleted_at IS NULL`
	if !includeDrafts {
		query += ` AND status = 'published'`
	}
	query += ` ORDER BY COALESCE(published_at, created_at) DESC, id`
	rows, err := d.db.Query(query)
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
	return tx.Commit()
}
