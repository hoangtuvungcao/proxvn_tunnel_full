package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"proxvn/backend/internal/models"

	"github.com/google/uuid"
)

func testDatabase(t *testing.T) *Database {
	t.Helper()
	d, err := NewDatabase(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	return d
}

func testUser(t *testing.T, d *Database, username string) *models.User {
	t.Helper()
	u := &models.User{Username: username, Email: username + "@example.test", Password: "old-hash", APIKey: NewAPIKey()}
	if err := d.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDatabaseCloseStopsBackgroundWork(t *testing.T) {
	d := testDatabase(t)
	started, stopped := make(chan struct{}), make(chan struct{})
	d.startBackground(func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(stopped)
	})
	<-started
	d.StartMaintenance(filepath.Join(t.TempDir(), "backup"), time.Hour, 7)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("Close returned before background work stopped")
	}
	if got := d.db.Stats().OpenConnections; got != 0 {
		t.Fatalf("open connections after Close = %d", got)
	}
	d.startBackground(func(context.Context) { t.Error("started work after Close") })
	// Registering maintenance concurrently with shutdown must not race Wait.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.StartMaintenance("unused", time.Hour, 7)
			if err := d.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}

func TestDatabaseFileNamesAndMemory(t *testing.T) {
	names := []string{"db #.sqlite", ":memory:"}
	if runtime.GOOS != "windows" {
		// '?' is a valid Unix filename character but is reserved on Windows.
		names = append(names, "db ? #.sqlite")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			dsn := name
			if name != ":memory:" {
				dsn = filepath.Join(t.TempDir(), name)
			}
			d, err := NewDatabase(dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			u := testUser(t, d, "user")
			if _, err := d.GetUserByID(u.ID.String()); err != nil {
				t.Fatal(err)
			}
			if name == ":memory:" {
				var mode string
				if err := d.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "memory" {
					t.Fatalf("expected in-memory database, mode=%q, err=%v", mode, err)
				}
			}
		})
	}
}

func testFileURI(path string) *url.URL {
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" {
		path = "/" + path
	}
	return &url.URL{Scheme: "file", Path: path}
}

func TestDatabasePathAndURIUseSameFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db # %23.sqlite")
	d, err := NewDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	u := testUser(t, d, "owner")
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"", "localhost"} {
		t.Run(host, func(t *testing.T) {
			uri := testFileURI(path)
			uri.Host = host
			d, err := NewDatabase(uri.String())
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if got, err := d.GetUserByID(u.ID.String()); err != nil || got.Username != u.Username {
				t.Fatalf("URI did not reopen the original file: user=%+v, err=%v", got, err)
			}
		})
	}
}

func TestDatabaseRelativePathsAndURIs(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct{ dsn, path string }{
		{"", "proxvn.db"},
		{"nested/db # %.sqlite", "nested/db # %.sqlite"},
		{"file:opaque%20%23%25.sqlite", "opaque #%.sqlite"},
	} {
		t.Run(tc.dsn, func(t *testing.T) {
			d, err := NewDatabase(tc.dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if _, err := os.Stat(tc.path); err != nil {
				t.Fatalf("database not created at requested relative path: %v", err)
			}
			var seq int
			var name, file string
			if err := d.db.QueryRow("PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
				t.Fatal(err)
			}
			want, err := filepath.Abs(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := os.Stat(want)
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(got, expected) {
				t.Fatalf("SQLite opened %q instead of %q", file, want)
			}
		})
	}
}

func TestDatabaseURIRejectsNonLocalAuthority(t *testing.T) {
	for _, dsn := range []string{"file://remote.invalid/db.sqlite", "file://user@localhost/db.sqlite", "file://localhost:123/db.sqlite"} {
		t.Run(dsn, func(t *testing.T) {
			db, err := NewDatabase(dsn)
			if db != nil {
				db.Close()
			}
			if err == nil || !strings.Contains(err.Error(), "local file") {
				t.Fatalf("nonlocal URI accepted: db=%v, err=%v", db, err)
			}
		})
	}
}

func TestUserNullableFieldsAndEmptyAPIKeys(t *testing.T) {
	d := testDatabase(t)
	if _, err := d.db.Exec(`INSERT INTO users (username, email, password, role, api_key) VALUES ('legacy', 'legacy@example.test', 'hash', NULL, NULL)`); err != nil {
		t.Fatal(err)
	}
	u, err := d.GetUserByUsername("legacy")
	if err != nil || u.APIKey != "" || u.Role != models.UserRoleUser {
		t.Fatalf("nullable user: user=%+v, err=%v", u, err)
	}
	if _, err := d.GetUserByID(u.ID.String()); err != nil {
		t.Fatal(err)
	}
	if users, err := d.GetAllUsers(); err != nil || len(users) != 1 {
		t.Fatalf("GetAllUsers count=%d, err=%v", len(users), err)
	}
	for i := 0; i < 2; i++ {
		u := &models.User{Username: fmt.Sprintf("no-key-%d", i), Email: fmt.Sprintf("no-key-%d@example.test", i), Password: "hash"}
		if err := d.CreateUser(u); err != nil {
			t.Fatalf("empty API key must be stored as NULL: %v", err)
		}
	}
	if _, err := d.GetUserByAPIKey(""); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("empty API key authenticated a user: %v", err)
	}
}

func TestEmailIdentityIsEnforcedByDatabase(t *testing.T) {
	d := testDatabase(t)
	u := &models.User{Username: "first", Email: " First@Example.Test ", Password: "hash"}
	if err := d.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	if u.Email != "first@example.test" {
		t.Fatalf("email was not normalized: %q", u.Email)
	}
	if got, err := d.GetUserByEmail(" FIRST@EXAMPLE.TEST "); err != nil || got.ID != u.ID {
		t.Fatalf("case-insensitive lookup: %+v, %v", got, err)
	}
	// Bypassing application prechecks must still preserve identity uniqueness.
	if _, err := d.db.Exec(`INSERT INTO users (username, email, password) VALUES ('duplicate', ' FIRST@Example.Test ', 'hash')`); err == nil {
		t.Fatal("database allowed a duplicate email identity")
	}
	v := testUser(t, d, "second")
	if err := d.SetUserEmail(v.ID.String(), " FIRST@example.test ", true); err == nil {
		t.Fatal("email change allowed a duplicate identity")
	}
	if got, err := d.GetUserByID(v.ID.String()); err != nil || got.Email != v.Email {
		t.Fatalf("failed email change was not rolled back: %+v, %v", got, err)
	}
	if !d.EmailInUse(" FIRST@example.test ", "") || d.EmailInUse(u.Email, u.ID.String()) {
		t.Fatal("EmailInUse does not share normalized identity rules")
	}
}

func TestDuplicateLegacyEmailMigrationFailsClearly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	d, err := NewDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`DROP INDEX idx_users_email_identity`,
		`DELETE FROM schema_versions WHERE version >= 7`,
		`INSERT INTO users (username, email, password) VALUES ('one', 'Email@example.test', 'hash'), ('two', 'email@example.test', 'hash')`,
	} {
		if _, err := d.db.Exec(query); err != nil {
			d.Close()
			t.Fatal(err)
		}
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d, err = NewDatabase(path)
	if d != nil || err == nil || !strings.Contains(err.Error(), "resolving accounts with duplicate email addresses") {
		t.Fatalf("migration must fail clearly without merging accounts: db=%v, err=%v", d, err)
	}
}

func TestTunnelUUIDLifecycleAndStats(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "owner")
	tunnel := &models.Tunnel{UserID: u.ID, Name: "tunnel", Protocol: "tcp", LocalHost: "127.0.0.1", LocalPort: 8080, Status: "inactive"}
	if err := d.CreateTunnel(tunnel); err != nil {
		t.Fatalf("creating tunnel with model UUID must satisfy FK: %v", err)
	}
	if err := d.UpdateTunnel(tunnel.ID.String(), u.ID.String(), "updated", "localhost", 8081); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateTunnelStatus(tunnel.ID.String(), "active"); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateTunnelLastSeen(tunnel.ID.String()); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetTunnelByID(strings.ToUpper(tunnel.ID.String()))
	if err != nil || got.Name != "updated" || got.Status != "active" {
		t.Fatalf("tunnel lookup/update with dashed UUID: %+v, %v", got, err)
	}
	if list, err := d.GetTunnelsByUserID(u.ID.String()); err != nil || len(list) != 1 {
		t.Fatalf("GetTunnelsByUserID: count=%d, err=%v", len(list), err)
	}
	stats, err := d.GetTunnelStats(tunnel.ID.String())
	if err != nil || stats.Connections != 0 || stats.LastActive.IsZero() || stats.TunnelID != tunnel.ID {
		t.Fatalf("empty tunnel stats: %+v, %v", stats, err)
	}
	connected := time.Now().UTC().Truncate(time.Microsecond)
	c := &models.Connection{TunnelID: tunnel.ID, RemoteAddr: "127.0.0.1:1234", ConnectedAt: connected, BytesUp: 5, BytesDown: 7}
	if err := d.CreateConnection(c); err != nil {
		t.Fatalf("creating connection with model UUID must satisfy FK: %v", err)
	}
	ended := connected.Add(time.Second)
	c.DisconnectedAt, c.BytesUp, c.BytesDown, c.Duration = &ended, 10, 20, 1
	if err := d.UpdateConnection(c); err != nil {
		t.Fatal(err)
	}
	stats, err = d.GetTunnelStats(tunnel.ID.String())
	if err != nil || stats.Connections != 1 || stats.BytesUp != 10 || stats.BytesDown != 20 || !stats.LastActive.Equal(connected) {
		t.Fatalf("connected tunnel stats: %+v, %v", stats, err)
	}
	if err := d.DeleteTunnel(tunnel.ID.String(), u.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.GetTunnelStats(tunnel.ID.String()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted tunnel stats: %v", err)
	}
}

func TestTunnelNullableFields(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "owner")
	var id string
	if err := d.db.QueryRow(`INSERT INTO tunnels (user_id, name, protocol, local_host, local_port) VALUES (?, 'legacy', 'tcp', 'localhost', 8080) RETURNING id`, NormID(u.ID.String())).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if got, err := d.GetTunnelByID(id); err != nil || got.PublicPort != 0 || got.ClientID != "" || got.AuthToken != "" {
		t.Fatalf("nullable tunnel: %+v, %v", got, err)
	}
	if list, err := d.GetAllTunnels(); err != nil || len(list) != 1 {
		t.Fatalf("all nullable tunnels: count=%d, err=%v", len(list), err)
	}
	if err := d.DeleteTunnelByAdmin(uuid.MustParse(id).String()); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentSubdomainLimit(t *testing.T) {
	d := testDatabase(t)
	u := testUser(t, d, "owner")
	const attempts, limit = 12, 3
	results := make(chan error, attempts)
	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results <- d.ClaimSubdomainWithLimit(u.ID.String(), fmt.Sprintf("claim-%d", i), limit)
		}(i)
	}
	wg.Wait()
	close(results)
	var successes int
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrSubdomainLimitReached) {
			t.Fatalf("unexpected claim result: %v", err)
		}
	}
	if successes != limit {
		t.Fatalf("successful concurrent claims=%d, want %d", successes, limit)
	}
	if err := d.ClaimSubdomain(u.ID.String(), "unlimited"); err != nil {
		t.Fatal(err)
	}
}

func TestReservationNullablePort(t *testing.T) {
	d := testDatabase(t)
	if _, err := d.db.Exec(`INSERT INTO reservations (client_key, subdomain, expires_at) VALUES ('live', 'live-sub', datetime('now', '+1 hour')), ('expired', 'expired-sub', datetime('now', '-1 hour'))`); err != nil {
		t.Fatal(err)
	}
	port, sub, ok, err := d.GetReservation("live")
	if err != nil || !ok || port != 0 || sub != "live-sub" {
		t.Fatalf("nullable reservation: port=%d, sub=%q, ok=%v, err=%v", port, sub, ok, err)
	}
	ports, subs, err := d.GetExpiredReservations()
	if err != nil || len(ports) != 0 || len(subs) != 1 || subs[0] != "expired-sub" {
		t.Fatalf("expired reservations: ports=%v, subs=%v, err=%v", ports, subs, err)
	}
}
