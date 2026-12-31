package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"server/internal/config"
)

func testConfig(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	return config.Config{
		Database: config.DatabaseConfig{Path: filepath.Join(root, "db", "okbook.db")},
	}
}

func testConfigWithPool(t *testing.T, maxOpen, maxIdle int, lifetime string) config.Config {
	t.Helper()
	cfg := testConfig(t)
	cfg.Database.Pool.MaxOpenConns = &maxOpen
	cfg.Database.Pool.MaxIdleConns = &maxIdle
	cfg.Database.Pool.ConnMaxLifetime = lifetime
	return cfg
}

func TestOpen_CreatesDatabaseAndRunsMigrations(t *testing.T) {
	cfg := testConfig(t)

	db, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	info, err := os.Stat(cfg.Database.Path)
	if err != nil {
		t.Fatalf("stat db file: %v", err)
	}
	if info.IsDir() {
		t.Fatalf("db path is a directory")
	}

	assertTableExists(t, db, "books")
	assertTableExists(t, db, "schema_migrations")

	for _, idx := range []string{
		"idx_books_uploaded_date",
		"idx_books_isbn",
		"idx_books_pinned",
	} {
		assertIndexExists(t, db, idx)
	}

	for _, version := range []string{"0001_create_books", "0002_books_remove_genre_id_unique_isbn", "0003_books_soft_delete"} {
		var got string
		if err := db.QueryRow(`SELECT version FROM schema_migrations WHERE version = ?`, version).Scan(&got); err != nil {
			t.Fatalf("migration version %q not recorded: %v", version, err)
		}
	}
}

func TestOpen_AppliesPragmas(t *testing.T) {
	cfg := testConfig(t)

	db, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	assertPragma(t, db, "journal_mode", "wal")
	assertPragmaInt(t, db, "synchronous", 1) // NORMAL
	assertPragmaInt(t, db, "foreign_keys", 1)
	assertPragmaInt(t, db, "busy_timeout", 5000)
}

func TestOpen_IsIdempotent(t *testing.T) {
	cfg := testConfig(t)

	db1, err := Open(cfg)
	if err != nil {
		t.Fatalf("first Open() error: %v", err)
	}
	if err := db1.Close(); err != nil {
		t.Fatalf("close first db: %v", err)
	}

	db2, err := Open(cfg)
	if err != nil {
		t.Fatalf("second Open() error: %v", err)
	}
	defer db2.Close()

	var count int
	if err := db2.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if count != 3 {
		t.Fatalf("migration count = %d, want 3", count)
	}
}

func TestOpen_EmptyPath(t *testing.T) {
	_, err := Open(config.Config{})
	if err == nil {
		t.Fatal("expected error for empty database path")
	}
}

func TestOpen_PathWithSpecialChars(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "db dir#1?x")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Database: config.DatabaseConfig{Path: filepath.Join(dir, "ok book#1?.db")}}

	db, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	if _, err := os.Stat(cfg.Database.Path); err != nil {
		t.Fatalf("stat db file: %v", err)
	}
	assertTableExists(t, db, "books")
}

func TestOpen_CreatesRestrictivePermissions(t *testing.T) {
	cfg := testConfig(t)

	db, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	dirInfo, err := os.Stat(filepath.Dir(cfg.Database.Path))
	if err != nil {
		t.Fatalf("stat db dir: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != 0o700 {
		t.Fatalf("db dir perms = %o, want 700", got)
	}

	fileInfo, err := os.Stat(cfg.Database.Path)
	if err != nil {
		t.Fatalf("stat db file: %v", err)
	}
	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Fatalf("db file perms = %o, want 600", got)
	}

	// WAL/SHM may exist while DB is open in WAL mode; if present they must be restrictive.
	for _, suffix := range []string{"-wal", "-shm"} {
		info, err := os.Stat(cfg.Database.Path + suffix)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatalf("stat %s: %v", suffix, err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("%s perms = %o, want 600", suffix, got)
		}
	}
}

func TestOpen_DoesNotModifyExistingPermissions(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "db")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "okbook.db")
	if err := os.WriteFile(dbPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// Simulate an existing auxiliary file with permissive mode.
	walPath := dbPath + "-wal"
	if err := os.WriteFile(walPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{Database: config.DatabaseConfig{Path: dbPath}}
	db, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirInfo.Mode().Perm(); got != 0o755 {
		t.Fatalf("existing db dir perms changed: %o", got)
	}
	fileInfo, err := os.Stat(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileInfo.Mode().Perm(); got != 0o644 {
		t.Fatalf("existing db file perms changed: %o", got)
	}
	walInfo, err := os.Stat(walPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := walInfo.Mode().Perm(); got != 0o644 {
		t.Fatalf("existing wal perms changed: %o", got)
	}
}

func TestOpen_CustomPoolSettings(t *testing.T) {
	cfg := testConfigWithPool(t, 7, 3, "45s")
	// Also validate parsed duration field as config.Load would.
	cfg.Database.Pool.ConnMaxLifetimeDuration = 45 * time.Second

	db, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	stats := db.Stats()
	if stats.MaxOpenConnections != 7 {
		t.Fatalf("MaxOpenConnections = %d, want 7", stats.MaxOpenConnections)
	}
	// database/sql does not expose max idle conns or lifetime directly via Stats,
	// but we can verify open-conn limit is applied and defaults path works.
	// MaxIdleConns/lifetime are applied via setters; verify no error and config values are used.
	if cfg.Database.Pool.MaxIdleConnsValue() != 3 {
		t.Fatalf("MaxIdleConnsValue = %d", cfg.Database.Pool.MaxIdleConnsValue())
	}
	if cfg.Database.Pool.ConnMaxLifetimeValue() != 45*time.Second {
		t.Fatalf("ConnMaxLifetimeValue = %v", cfg.Database.Pool.ConnMaxLifetimeValue())
	}
}

func TestOpen_DefaultPoolWhenUnset(t *testing.T) {
	cfg := testConfig(t) // no pool fields set

	db, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	defer db.Close()

	stats := db.Stats()
	if stats.MaxOpenConnections != 1 {
		t.Fatalf("MaxOpenConnections = %d, want 1", stats.MaxOpenConnections)
	}
}

func assertTableExists(t *testing.T, db *sql.DB, name string) {
	t.Helper()
	var got string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&got)
	if err != nil {
		t.Fatalf("table %q not found: %v", name, err)
	}
}

func assertIndexExists(t *testing.T, db *sql.DB, name string) {
	t.Helper()
	var got string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='index' AND name=?`, name).Scan(&got)
	if err != nil {
		t.Fatalf("index %q not found: %v", name, err)
	}
}

func assertPragma(t *testing.T, db *sql.DB, name, want string) {
	t.Helper()
	var got string
	if err := db.QueryRow(`PRAGMA ` + name).Scan(&got); err != nil {
		t.Fatalf("pragma %s: %v", name, err)
	}
	if got != want {
		t.Fatalf("pragma %s = %q, want %q", name, got, want)
	}
}

func assertPragmaInt(t *testing.T, db *sql.DB, name string, want int) {
	t.Helper()
	var got int
	if err := db.QueryRow(`PRAGMA ` + name).Scan(&got); err != nil {
		t.Fatalf("pragma %s: %v", name, err)
	}
	if got != want {
		t.Fatalf("pragma %s = %d, want %d", name, got, want)
	}
}
