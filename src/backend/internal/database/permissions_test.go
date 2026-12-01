package database

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDatabaseFilesArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not Windows ACLs")
	}
	for _, uri := range []bool{false, true} {
		t.Run(map[bool]string{false: "path", true: "URI"}[uri], func(t *testing.T) {
			parent := filepath.Join(t.TempDir(), "private", "state")
			path := filepath.Join(parent, "db ? #.sqlite")
			dsn := path
			if uri {
				dsn = testFileURI(path).String()
			}
			db, err := NewDatabase(dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			for _, name := range []string{parent, filepath.Dir(parent), path, path + "-wal", path + "-shm"} {
				info, err := os.Stat(name)
				if err != nil {
					t.Fatal(err)
				}
				want := os.FileMode(0o600)
				if info.IsDir() {
					want = 0o700
				}
				if got := info.Mode().Perm(); got != want {
					t.Errorf("%s mode = %04o; want %04o", filepath.Base(name), got, want)
				}
			}
		})
	}
}

func TestExistingDatabaseIsSecuredWithoutChangingParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not Windows ACLs")
	}
	parent := filepath.Join(t.TempDir(), "existing")
	if err := os.Mkdir(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "existing.sqlite")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := NewDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	info, err := os.Stat(parent)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o755 {
		t.Fatalf("existing parent mode changed to %04o", got)
	}
	info, err = os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("existing database mode = %04o; want 0600", got)
	}
}

func TestReadWriteURIWithoutCreateDoesNotCreateParent(t *testing.T) {
	for _, mode := range []string{"rw", "ro"} {
		t.Run(mode, func(t *testing.T) {
			parent := filepath.Join(t.TempDir(), "must-not-exist")
			uri := testFileURI(filepath.Join(parent, "db.sqlite"))
			uri.RawQuery = "mode=" + mode
			if db, err := NewDatabase(uri.String()); err == nil {
				db.Close()
				t.Fatal("missing database unexpectedly opened")
			}
			if _, err := os.Stat(parent); !os.IsNotExist(err) {
				t.Fatalf("non-create mode created parent: %v", err)
			}
		})
	}
}

func TestMemoryURIsDoNotCreateFiles(t *testing.T) {
	for _, dsn := range []string{"file:%3Amemory%3A", "file:permission-memory?mode=memory&cache=shared", "file:/permission-memory?vfs=memdb"} {
		t.Run(dsn, func(t *testing.T) {
			db, err := NewDatabase(dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var file string
			var seq int
			var name string
			if err := db.db.QueryRow("PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
				t.Fatal(err)
			}
			if file != "" && dsn != "file:/permission-memory?vfs=memdb" {
				t.Fatalf("memory URI opened disk file %q", file)
			}
		})
	}
}

func TestPrepareSecuresExistingSidecarsThroughSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix symlink and permission semantics")
	}
	parent := t.TempDir()
	path := filepath.Join(parent, "actual.sqlite")
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		file, err := os.OpenFile(path+suffix, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := file.Chmod(0o644); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(parent, "alias.sqlite")
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	if err := prepareDatabaseFile(alias, "rw"); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		info, err := os.Stat(path + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("existing %q mode = %04o; want 0600", suffix, got)
		}
	}
}
