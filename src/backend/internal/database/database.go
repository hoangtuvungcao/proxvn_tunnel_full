package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"proxvn/backend/internal/models"

	_ "modernc.org/sqlite" // pure Go: static, cross-platform builds without cgo
)

type Database struct {
	db              *sql.DB
	backgroundCtx   context.Context
	cancel          context.CancelFunc
	backgroundMu    sync.Mutex
	backgroundWG    sync.WaitGroup
	closed          bool
	closeOnce       sync.Once
	closeErr        error
	blogRevision    atomic.Uint64
	metricsMu       sync.Mutex
	metricsCached   *models.Metrics
	metricsCachedAt time.Time
}

func NewDatabase(dsn string) (*Database, error) {
	// If dsn is empty, use default SQLite file
	if dsn == "" {
		dsn = "./proxvn.db"
	}

	// Escape file names rather than treating '?' and '#' in a path as URI
	// delimiters. Explicit SQLite file URIs retain their existing options.
	var uri *url.URL
	var err error
	if dsn == ":memory:" {
		uri = &url.URL{Scheme: "file", Opaque: ":memory:"}
	} else if strings.HasPrefix(dsn, "file:") {
		uri, err = url.Parse(dsn)
		if err != nil {
			return nil, fmt.Errorf("invalid database URI: %w", err)
		}
	} else {
		uri = databasePathURI(dsn)
	}
	query := uri.Query()
	// Keep the filesystem preparation and SQLite's URI interpretation aligned.
	if len(query["mode"]) > 1 || len(query["vfs"]) > 1 {
		return nil, fmt.Errorf("database URI must not repeat mode or vfs")
	}
	if uri.User != nil || (uri.Host != "" && uri.Host != "localhost") {
		return nil, fmt.Errorf("database URI must reference a local file")
	}
	filePath := uri.Path // URL.Path is already percent-decoded.
	if uri.Opaque != "" {
		filePath, err = url.PathUnescape(uri.Opaque)
		if err != nil {
			return nil, fmt.Errorf("invalid database file path: %w", err)
		}
	}
	if strings.ContainsRune(filePath, '\x00') {
		return nil, fmt.Errorf("database file path contains a NUL character")
	}
	// SQLite's Windows VFS accepts /C:/ in a file URI, while Go's file
	// operations require C:\. Keep permissions and SQLite on the same file.
	if runtime.GOOS == "windows" && len(filePath) >= 3 && filePath[0] == '/' && filePath[2] == ':' {
		filePath = filePath[1:]
	}
	inMemory := filePath == ":memory:" || query.Get("mode") == "memory" || query.Get("vfs") == "memdb"
	if !inMemory && filePath != "" {
		if err := prepareDatabaseFile(filepath.FromSlash(filePath), query.Get("mode")); err != nil {
			return nil, fmt.Errorf("failed to secure database file: %w", err)
		}
	}
	for _, pragma := range []string{"journal_mode(WAL)", "synchronous(NORMAL)", "busy_timeout(5000)", "foreign_keys(1)", "cache_size(-16000)"} {
		query.Add("_pragma", pragma)
	}
	query.Set("_txlock", "immediate")
	uri.RawQuery = query.Encode()

	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// SQLite optimized settings
	// Cho phép nhiều concurrent readers
	// SQLite allows a single writer; a small pool avoids lock contention while
	// still permitting concurrent WAL readers.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute) // Recycle connections
	db.SetConnMaxIdleTime(5 * time.Minute)  // Close idle connections
	if inMemory {
		// A private in-memory SQLite database belongs to its connection. Keep
		// that connection alive for the complete Database lifetime.
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxLifetime(0)
		db.SetConnMaxIdleTime(0)
	}

	backgroundCtx, cancel := context.WithCancel(context.Background())
	database := &Database{
		db:            db,
		backgroundCtx: backgroundCtx,
		cancel:        cancel,
	}

	if err := database.migrate(); err != nil {
		cancel()
		_ = db.Close()
		return nil, fmt.Errorf("failed to migrate database: %w", err)
	}

	// Start checkpoint ticker every 5 minutes
	database.startCheckpointTicker(5 * time.Minute)

	// Start cleanup routine
	database.cleanupOldConnections()

	log.Println("[database] SQLite3 initialized with optimizations")
	return database, nil
}

// databasePathURI escapes a native filename without turning a relative path or
// Windows drive into a URI authority. UNC paths retain an empty authority and
// their leading double slash in the path, as required by SQLite.
func databasePathURI(path string) *url.URL {
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" && len(path) >= 2 && path[1] == ':' {
		path = "/" + path
	}
	return &url.URL{Scheme: "file", Path: path, OmitHost: !strings.HasPrefix(path, "/")}
}

// prepareDatabaseFile creates state privately before SQLite opens it. SQLite
// inherits the main file's mode for new WAL, SHM and rollback-journal files.
func prepareDatabaseFile(path, mode string) error {
	flags := os.O_RDWR
	switch mode {
	case "", "rwc":
		// MkdirAll only applies this mode to newly created directories. Never
		// chmod an existing parent, which might be the application's cwd.
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		flags |= os.O_CREATE
	case "rw":
	case "ro":
		flags = os.O_RDONLY
	default:
		return fmt.Errorf("invalid database access mode %q", mode)
	}
	if err := secureDatabaseFile(path, flags); err != nil {
		return err
	}
	// SQLite resolves the main file's symlinks before locating its sidecars.
	actualPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	// Old deployments may already have sidecars created with a broader mode.
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		sidecar := actualPath + suffix
		info, err := os.Lstat(sidecar)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("database sidecar must be a regular file")
		}
		if err := secureDatabaseFile(sidecar, os.O_RDONLY); err != nil {
			return err
		}
	}
	return nil
}

func secureDatabaseFile(path string, flags int) error {
	info, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("database state must be a regular file")
	}
	file, err := os.OpenFile(path, flags, 0o600) // #nosec G304 -- operator-configured local DB path, resolved and validated before use.
	if err != nil {
		return err
	}
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func (d *Database) startCheckpointTicker(interval time.Duration) {
	d.startBackground(func(ctx context.Context) {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := d.db.ExecContext(ctx, "PRAGMA wal_checkpoint(PASSIVE);"); err != nil && ctx.Err() == nil {
					log.Printf("[database] SQLite WAL checkpoint error: %v", err)
				}
			}
		}
	})
}

// startBackground synchronizes registration with Close so no job can be
// started after shutdown or race a WaitGroup.Wait call.
func (d *Database) startBackground(run func(context.Context)) {
	d.backgroundMu.Lock()
	defer d.backgroundMu.Unlock()
	if d.closed {
		return
	}
	d.backgroundWG.Add(1)
	go func() {
		defer d.backgroundWG.Done()
		run(d.backgroundCtx)
	}()
}

func (d *Database) migrate() error {
	// Enable foreign keys
	if _, err := d.db.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		return fmt.Errorf("failed to enable foreign keys: %w", err)
	}

	// Create schema_versions table if not exists
	_, err := d.db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_versions (
			version INTEGER PRIMARY KEY,
			applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to create schema_versions: %w", err)
	}

	// Get current version
	var currentVersion int
	err = d.db.QueryRow("SELECT COALESCE(MAX(version), 0) FROM schema_versions").Scan(&currentVersion)
	if err != nil {
		return fmt.Errorf("failed to read schema version: %w", err)
	}

	migrations := map[int][]string{
		1: {
			`CREATE TABLE IF NOT EXISTS users (
				id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
				username TEXT UNIQUE NOT NULL,
				email TEXT UNIQUE NOT NULL,
				password TEXT NOT NULL,
				role TEXT DEFAULT 'user',
				api_key TEXT UNIQUE,
				created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
			);`,
			`CREATE TABLE IF NOT EXISTS tunnels (
				id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
				user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
				name TEXT NOT NULL,
				protocol TEXT NOT NULL CHECK (protocol IN ('tcp', 'udp', 'http')),
				local_host TEXT NOT NULL,
				local_port INTEGER NOT NULL CHECK (local_port > 0 AND local_port < 65536),
				public_port INTEGER UNIQUE,
				status TEXT DEFAULT 'inactive',
				client_id TEXT,
				auth_token TEXT,
				created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
				updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
				last_seen DATETIME DEFAULT CURRENT_TIMESTAMP
			);`,
			`CREATE TABLE IF NOT EXISTS connections (
				id TEXT PRIMARY KEY DEFAULT (lower(hex(randomblob(16)))),
				tunnel_id TEXT NOT NULL REFERENCES tunnels(id) ON DELETE CASCADE,
				remote_addr TEXT NOT NULL,
				connected_at DATETIME DEFAULT CURRENT_TIMESTAMP,
				disconnected_at DATETIME,
				bytes_up INTEGER DEFAULT 0,
				bytes_down INTEGER DEFAULT 0,
				duration INTEGER DEFAULT 0
			);`,
			`CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);`,
			`CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);`,
			`CREATE INDEX IF NOT EXISTS idx_users_api_key ON users(api_key);`,
			`CREATE INDEX IF NOT EXISTS idx_tunnels_user_id ON tunnels(user_id);`,
			`CREATE INDEX IF NOT EXISTS idx_tunnels_public_port ON tunnels(public_port);`,
			`CREATE INDEX IF NOT EXISTS idx_tunnels_status ON tunnels(status);`,
			`CREATE INDEX IF NOT EXISTS idx_connections_tunnel_id ON connections(tunnel_id);`,
			`CREATE INDEX IF NOT EXISTS idx_connections_connected_at ON connections(connected_at);`,
			`CREATE TRIGGER IF NOT EXISTS update_users_updated_at 
			AFTER UPDATE ON users
			FOR EACH ROW
			BEGIN
				UPDATE users SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
			END;`,
			`CREATE TRIGGER IF NOT EXISTS update_tunnels_updated_at
			AFTER UPDATE ON tunnels
			FOR EACH ROW
			BEGIN
				UPDATE tunnels SET updated_at = CURRENT_TIMESTAMP WHERE id = NEW.id;
			END;`,
		},
		2: {
			`CREATE TABLE IF NOT EXISTS reservations (
				client_key TEXT PRIMARY KEY,
				port INTEGER,
				subdomain TEXT,
				expires_at DATETIME NOT NULL
			);`,
			`CREATE INDEX IF NOT EXISTS idx_reservations_expires_at ON reservations(expires_at);`,
		},
		4: {
			`CREATE TABLE IF NOT EXISTS subdomain_claims (
				subdomain TEXT PRIMARY KEY,
				user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
				created_at DATETIME DEFAULT CURRENT_TIMESTAMP
			);`,
			`CREATE INDEX IF NOT EXISTS idx_subdomain_claims_user ON subdomain_claims(user_id);`,
		},
		5: {
			`ALTER TABLE subdomain_claims ADD COLUMN last_used_at DATETIME`,
		},
		6: {
			`ALTER TABLE users ADD COLUMN email_verified INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE users ADD COLUMN lang TEXT NOT NULL DEFAULT 'vi'`,
			`ALTER TABLE users ADD COLUMN marketing_opt_in INTEGER NOT NULL DEFAULT 0`,
			// Accounts created before email verification existed are trusted.
			`UPDATE users SET email_verified = 1`,
			`CREATE TABLE IF NOT EXISTS email_tokens (
				token_hash TEXT PRIMARY KEY,
				user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
				purpose TEXT NOT NULL,
				data TEXT NOT NULL DEFAULT '',
				expires_at DATETIME NOT NULL,
				created_at DATETIME DEFAULT CURRENT_TIMESTAMP
			);`,
			`CREATE INDEX IF NOT EXISTS idx_email_tokens_user ON email_tokens(user_id, purpose);`,
			`CREATE TABLE IF NOT EXISTS login_ips (
				user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
				ip TEXT NOT NULL,
				first_seen DATETIME DEFAULT CURRENT_TIMESTAMP,
				last_seen DATETIME DEFAULT CURRENT_TIMESTAMP,
				PRIMARY KEY (user_id, ip)
			);`,
		},
		7: {
			// Registration and email changes must share a database-enforced
			// identity rule; an application precheck cannot prevent races.
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_identity ON users(lower(trim(email)));`,
		},
		8: {
			`CREATE TABLE IF NOT EXISTS blog_posts (
				id TEXT PRIMARY KEY,
				language TEXT NOT NULL CHECK (language IN ('en', 'vi')),
				slug TEXT NOT NULL,
				title TEXT NOT NULL,
				description TEXT NOT NULL,
				content TEXT NOT NULL,
				format TEXT NOT NULL CHECK (format IN ('markdown', 'html')),
				status TEXT NOT NULL CHECK (status IN ('draft', 'published')),
				author TEXT NOT NULL,
				created_at DATETIME NOT NULL,
				updated_at DATETIME NOT NULL,
				published_at DATETIME,
				deleted_at DATETIME,
				UNIQUE (language, slug)
			);`,
			`CREATE INDEX IF NOT EXISTS idx_blog_posts_public ON blog_posts(status, deleted_at, published_at);`,
		},
		9: {
			`ALTER TABLE users ADD COLUMN display_name TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE users ADD COLUMN pending_email TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE users ADD COLUMN avatar BLOB`,
		},
		10: {
			`CREATE INDEX IF NOT EXISTS idx_blog_posts_lang_public ON blog_posts(language, status, deleted_at, published_at, created_at);`,
		},
		11: {
			`CREATE INDEX IF NOT EXISTS idx_connections_disconnected_at ON connections(disconnected_at);`,
			`CREATE INDEX IF NOT EXISTS idx_email_tokens_expires_at ON email_tokens(expires_at);`,
			`CREATE INDEX IF NOT EXISTS idx_login_ips_last_seen ON login_ips(last_seen);`,
		},
		12: {
			`ALTER TABLE users ADD COLUMN totp_secret TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE users ADD COLUMN totp_enabled INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE users ADD COLUMN last_totp_step INTEGER NOT NULL DEFAULT 0`,
		},
		3: {
			`CREATE TABLE IF NOT EXISTS settings (
				key TEXT PRIMARY KEY,
				value TEXT NOT NULL,
				updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
			);`,
		},
	}

	for version := currentVersion + 1; version <= len(migrations); version++ {
		tx, err := d.db.Begin()
		if err != nil {
			return fmt.Errorf("failed to start transaction for migration version %d: %w", version, err)
		}
		for _, query := range migrations[version] {
			if _, err := tx.Exec(query); err != nil {
				_ = tx.Rollback()
				if version == 7 && strings.Contains(err.Error(), "UNIQUE constraint failed") {
					return fmt.Errorf("migration version 7 requires resolving accounts with duplicate email addresses (ignoring case and surrounding spaces): %w", err)
				}
				return fmt.Errorf("migration version %d failed query: %s, error: %w", version, query, err)
			}
		}
		if _, err := tx.Exec("INSERT INTO schema_versions (version) VALUES ($1)", version); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("failed to record migration version %d: %w", version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("failed to commit migration version %d: %w", version, err)
		}
		log.Printf("[database] SQLite3 migration version %d applied successfully", version)
	}

	log.Println("[database] SQLite3 migrations checked and completed successfully")
	return nil
}

func (d *Database) Close() error {
	d.closeOnce.Do(func() {
		d.backgroundMu.Lock()
		d.closed = true
		d.cancel()
		d.backgroundMu.Unlock()
		d.backgroundWG.Wait()
		d.closeErr = d.db.Close()
	})
	return d.closeErr
}

func (d *Database) CreateUser(user *models.User) error {
	query := `
		INSERT INTO users (username, email, password, role, api_key, email_verified, lang, marketing_opt_in)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at
	`
	if user.Lang == "" {
		user.Lang = "vi"
	}
	user.Email = normalizeEmail(user.Email)
	if user.Role == "" {
		user.Role = models.UserRoleUser
	}

	key := sql.NullString{String: user.APIKey, Valid: user.APIKey != ""}
	err := d.db.QueryRow(query, user.Username, user.Email, user.Password, user.Role, key, user.EmailVerified, user.Lang, user.MarketingOptIn).
		Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)

	return err
}

func (d *Database) GetUserByUsername(username string) (*models.User, error) {
	return scanUser(d.db.QueryRow(`SELECT `+userCols+` FROM users WHERE username = ?`, username))
}

func (d *Database) GetUserByAPIKey(apiKey string) (*models.User, error) {
	if apiKey == "" {
		return nil, sql.ErrNoRows
	}
	return scanUser(d.db.QueryRow(`SELECT `+userCols+` FROM users WHERE api_key = ?`, apiKey))
}

func (d *Database) GetAllUsers() ([]*models.User, error) {
	rows, err := d.db.Query(`SELECT ` + userCols + ` FROM users ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*models.User
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}

	return users, rows.Err()
}

// ListUsersPage returns filtered users for one page along with the total matching count.
func (d *Database) ListUsersPage(role, q string, limit, offset int) ([]*models.User, int, error) {
	where := `1=1`
	var args []any
	if role == models.UserRoleAdmin || role == models.UserRoleUser {
		where += ` AND role = ?`
		args = append(args, role)
	}
	if trimmed := strings.TrimSpace(q); trimmed != "" {
		like := escapeLikePattern(trimmed)
		where += ` AND (lower(username) LIKE ? ESCAPE '\' OR lower(email) LIKE ? ESCAPE '\' OR lower(display_name) LIKE ? ESCAPE '\')`
		args = append(args, like, like, like)
	}
	var total int
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM users WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || offset >= total || limit <= 0 {
		return []*models.User{}, total, nil
	}
	pageArgs := append(args, limit, offset)
	rows, err := d.db.Query(`SELECT `+userCols+` FROM users WHERE `+where+` ORDER BY created_at DESC, id LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	users := make([]*models.User, 0, limit)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, user)
	}
	return users, total, rows.Err()
}

func (d *Database) CreateTunnel(tunnel *models.Tunnel) error {
	query := `
		INSERT INTO tunnels (user_id, name, protocol, local_host, local_port, public_port, status, client_id, auth_token)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at, updated_at, last_seen
	`

	err := d.db.QueryRow(query,
		NormID(tunnel.UserID.String()), tunnel.Name, tunnel.Protocol,
		tunnel.LocalHost, tunnel.LocalPort, sql.NullInt64{Int64: int64(tunnel.PublicPort), Valid: tunnel.PublicPort != 0},
		tunnel.Status, tunnel.ClientID, tunnel.AuthToken,
	).Scan(&tunnel.ID, &tunnel.CreatedAt, &tunnel.UpdatedAt, &tunnel.LastSeen)

	return err
}

func (d *Database) GetTunnelsByUserID(userID string) ([]*models.Tunnel, error) {
	query := `
		SELECT id, user_id, name, protocol, local_host, local_port, public_port, 
			   status, client_id, auth_token, created_at, updated_at, last_seen
		FROM tunnels WHERE user_id = $1 ORDER BY created_at DESC
	`

	rows, err := d.db.Query(query, NormID(userID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tunnels []*models.Tunnel
	for rows.Next() {
		tunnel, err := scanTunnel(rows)
		if err != nil {
			return nil, err
		}
		tunnels = append(tunnels, tunnel)
	}

	return tunnels, rows.Err()
}

func (d *Database) GetTunnelByID(tunnelID string) (*models.Tunnel, error) {
	query := `
		SELECT id, user_id, name, protocol, local_host, local_port, public_port,
			   status, client_id, auth_token, created_at, updated_at, last_seen
		FROM tunnels WHERE id = $1
	`

	return scanTunnel(d.db.QueryRow(query, NormID(tunnelID)))
}

func (d *Database) GetTunnelByPublicPort(port int) (*models.Tunnel, error) {
	query := `
		SELECT id, user_id, name, protocol, local_host, local_port, public_port,
			   status, client_id, auth_token, created_at, updated_at, last_seen
		FROM tunnels WHERE public_port = $1
	`

	return scanTunnel(d.db.QueryRow(query, port))
}

func (d *Database) GetAllTunnels() ([]*models.Tunnel, error) {
	query := `
		SELECT id, user_id, name, protocol, local_host, local_port, public_port,
			   status, client_id, auth_token, created_at, updated_at, last_seen
		FROM tunnels ORDER BY created_at DESC
	`

	rows, err := d.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tunnels []*models.Tunnel
	for rows.Next() {
		tunnel, err := scanTunnel(rows)
		if err != nil {
			return nil, err
		}
		tunnels = append(tunnels, tunnel)
	}

	return tunnels, rows.Err()
}

func scanTunnel(row interface{ Scan(...any) error }) (*models.Tunnel, error) {
	tunnel := &models.Tunnel{}
	var publicPort sql.NullInt64
	var status, clientID, authToken sql.NullString
	err := row.Scan(&tunnel.ID, &tunnel.UserID, &tunnel.Name, &tunnel.Protocol,
		&tunnel.LocalHost, &tunnel.LocalPort, &publicPort, &status, &clientID, &authToken,
		&tunnel.CreatedAt, &tunnel.UpdatedAt, &tunnel.LastSeen)
	if err != nil {
		return nil, err
	}
	tunnel.PublicPort = int(publicPort.Int64)
	tunnel.Status, tunnel.ClientID, tunnel.AuthToken = status.String, clientID.String, authToken.String
	return tunnel, nil
}

func (d *Database) UpdateTunnel(tunnelID, userID, name, localHost string, localPort int) error {
	query := `
		UPDATE tunnels 
		SET name = COALESCE(NULLIF($3, ''), name),
		    local_host = COALESCE(NULLIF($4, ''), local_host),
		    local_port = CASE WHEN $5 > 0 THEN $5 ELSE local_port END
		WHERE id = $1 AND user_id = $2
	`
	result, err := d.db.Exec(query, NormID(tunnelID), NormID(userID), name, localHost, localPort)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("tunnel not found or access denied")
	}
	return nil
}

func (d *Database) UpdateTunnelStatus(tunnelID string, status string) error {
	query := `
		UPDATE tunnels SET status = $1, last_seen = CURRENT_TIMESTAMP
		WHERE id = $2
	`
	_, err := d.db.Exec(query, status, NormID(tunnelID))
	return err
}

func (d *Database) UpdateTunnelLastSeen(tunnelID string) error {
	query := `UPDATE tunnels SET last_seen = CURRENT_TIMESTAMP WHERE id = $1`
	_, err := d.db.Exec(query, NormID(tunnelID))
	return err
}

func (d *Database) DeleteTunnel(tunnelID, userID string) error {
	query := `DELETE FROM tunnels WHERE id = $1 AND user_id = $2`
	result, err := d.db.Exec(query, NormID(tunnelID), NormID(userID))
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("tunnel not found or access denied")
	}
	return nil
}

func (d *Database) IsPortAvailable(port int) bool {
	query := `SELECT COUNT(*) FROM tunnels WHERE public_port = $1`
	var count int
	err := d.db.QueryRow(query, port).Scan(&count)
	if err != nil {
		return false
	}
	return count == 0
}

func (d *Database) CreateConnection(conn *models.Connection) error {
	query := `
		INSERT INTO connections (tunnel_id, remote_addr, connected_at, bytes_up, bytes_down, duration)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`

	return d.db.QueryRow(query,
		NormID(conn.TunnelID.String()), conn.RemoteAddr, conn.ConnectedAt,
		conn.BytesUp, conn.BytesDown, conn.Duration,
	).Scan(&conn.ID)
}

func (d *Database) UpdateConnection(conn *models.Connection) error {
	query := `
		UPDATE connections 
		SET disconnected_at = $1, bytes_up = $2, bytes_down = $3, duration = $4
		WHERE id = $5
	`

	_, err := d.db.Exec(query,
		conn.DisconnectedAt, conn.BytesUp, conn.BytesDown, conn.Duration, NormID(conn.ID.String()),
	)

	return err
}

const metricsCacheTTL = 5 * time.Second

func (d *Database) GetMetrics() (*models.Metrics, error) {
	d.metricsMu.Lock()
	defer d.metricsMu.Unlock()
	if d.metricsCached != nil && time.Since(d.metricsCachedAt) < metricsCacheTTL {
		copyVal := *d.metricsCached
		return &copyVal, nil
	}

	metrics := &models.Metrics{}

	// Active tunnels
	if err := d.db.QueryRow(`SELECT COUNT(*) FROM tunnels WHERE status = 'active'`).Scan(&metrics.ActiveTunnels); err != nil {
		return nil, err
	}

	// Connections count + total bytes in one pass.
	if err := d.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(bytes_up), 0), COALESCE(SUM(bytes_down), 0) FROM connections`).
		Scan(&metrics.TotalConnections, &metrics.TotalBytesUp, &metrics.TotalBytesDown); err != nil {
		return nil, err
	}

	// Active users (users with active tunnels in last hour)
	if err := d.db.QueryRow(`
		SELECT COUNT(DISTINCT t.user_id)
		FROM tunnels t
		WHERE t.status = 'active' AND t.last_seen > datetime('now', '-1 hour')
	`).Scan(&metrics.ActiveUsers); err != nil {
		return nil, err
	}

	stored := *metrics
	d.metricsCached = &stored
	d.metricsCachedAt = time.Now()
	return metrics, nil
}

func (d *Database) GetTunnelStats(tunnelID string) (*models.TunnelStats, error) {
	stats := &models.TunnelStats{}

	query := `
		SELECT 
			t.id,
			COUNT(c.id) as connections,
			COALESCE(SUM(bytes_up), 0) as bytes_up,
			COALESCE(SUM(bytes_down), 0) as bytes_down,
			COALESCE(MAX(connected_at), t.created_at) as last_active
		FROM tunnels t
		LEFT JOIN connections c ON c.tunnel_id = t.id
		WHERE t.id = $1
		GROUP BY t.id
	`

	var lastActive any
	err := d.db.QueryRow(query, NormID(tunnelID)).Scan(
		&stats.TunnelID, &stats.Connections, &stats.BytesUp, &stats.BytesDown, &lastActive,
	)

	if err != nil {
		return nil, err
	}
	// SQLite expressions do not retain the declared DATETIME type, so the
	// driver can return text even though the source columns scan as time.Time.
	switch value := lastActive.(type) {
	case time.Time:
		stats.LastActive = value
	case string:
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999 -0700 MST", "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"} {
			if parsed, parseErr := time.Parse(layout, value); parseErr == nil {
				stats.LastActive = parsed
				break
			}
		}
		if stats.LastActive.IsZero() {
			return nil, fmt.Errorf("invalid tunnel activity timestamp")
		}
	default:
		return nil, fmt.Errorf("invalid tunnel activity timestamp type %T", lastActive)
	}

	return stats, nil
}

func (d *Database) GetDB() *sql.DB {
	return d.db
}
