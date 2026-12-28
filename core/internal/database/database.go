package database

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"server/internal/config"

	_ "modernc.org/sqlite"
)

// Open opens (or creates) the SQLite database configured in cfg, applies
// required pragmas, and runs versioned migrations.
func Open(cfg config.Config) (*sql.DB, error) {
	dbPath := strings.TrimSpace(cfg.Database.Path)
	if dbPath == "" {
		return nil, fmt.Errorf("database path is empty")
	}

	createdDB, err := prepareDatabasePath(dbPath)
	if err != nil {
		return nil, err
	}

	dsn := sqliteDSN(dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database %q: %w", dbPath, err)
	}

	// SQLite is a single-writer database. Limiting open connections avoids
	// unnecessary SQLITE_BUSY contention while keeping WAL mode enabled.
	db.SetMaxOpenConns(cfg.Database.Pool.MaxOpenConnsValue())
	db.SetMaxIdleConns(cfg.Database.Pool.MaxIdleConnsValue())
	db.SetConnMaxLifetime(cfg.Database.Pool.ConnMaxLifetimeValue())

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect sqlite database %q: %w", dbPath, err)
	}

	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate sqlite database %q: %w", dbPath, err)
	}

	// Tighten permissions on SQLite auxiliary files when safe to do so.
	// If we created the DB file, always enforce. If the DB already existed,
	// only normalize aux files when the main DB is already restrictive
	// (crash-recovery case) and never modify permissive user-owned DBs.
	ensureAuxiliaryFilePerms(dbPath, createdDB)

	return db, nil
}

func prepareDatabasePath(dbPath string) (createdDB bool, err error) {
	dir := filepath.Dir(dbPath)
	if err := ensureDBDir(dir); err != nil {
		return false, err
	}

	info, err := os.Stat(dbPath)
	if err == nil {
		if info.IsDir() {
			return false, fmt.Errorf("database path %q is a directory", dbPath)
		}
		// Existing DB file: do not touch permissions.
		return false, nil
	}
	if !os.IsNotExist(err) {
		return false, fmt.Errorf("stat database path %q: %w", dbPath, err)
	}

	f, err := os.OpenFile(dbPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			// Created concurrently by another process; treat as existing and
			// do not modify its permissions.
			return false, nil
		}
		return false, fmt.Errorf("create database file %q: %w", dbPath, err)
	}
	if err := f.Close(); err != nil {
		return false, fmt.Errorf("close database file %q: %w", dbPath, err)
	}
	// Best-effort against umask; safe because we just created this file.
	if err := os.Chmod(dbPath, 0o600); err != nil {
		return false, fmt.Errorf("set database file permissions %q: %w", dbPath, err)
	}
	return true, nil
}

func ensureDBDir(dir string) error {
	clean := filepath.Clean(dir)
	info, err := os.Stat(clean)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("database directory path %q exists but is not a directory", clean)
		}
		// Existing directory: do not touch permissions.
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("stat database directory %q: %w", clean, err)
	}

	// Record missing path components so we only tighten directories we created.
	missing := make([]string, 0, 2)
	for p := clean; ; p = filepath.Dir(p) {
		_, err := os.Stat(p)
		if err == nil {
			break
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("stat database directory %q: %w", p, err)
		}
		missing = append(missing, p)
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
	}

	if err := os.MkdirAll(clean, 0o700); err != nil {
		return fmt.Errorf("create database directory %q: %w", clean, err)
	}
	for _, p := range missing {
		// Best effort against umask; only for directories that did not exist.
		if err := os.Chmod(p, 0o700); err != nil {
			return fmt.Errorf("set database directory permissions %q: %w", p, err)
		}
	}
	return nil
}

func ensureAuxiliaryFilePerms(dbPath string, createdDB bool) {
	dbInfo, err := os.Stat(dbPath)
	if err != nil || dbInfo.IsDir() {
		return
	}
	if !createdDB && dbInfo.Mode().Perm()&0o077 != 0 {
		// Existing user DB is not restrictive; do not touch auxiliary files.
		return
	}

	for _, suffix := range []string{"-wal", "-shm"} {
		name := dbPath + suffix
		info, err := os.Stat(name)
		if err != nil || info.IsDir() {
			continue
		}
		if info.Mode().Perm()&0o077 == 0 {
			continue
		}
		// Best effort: only when DB is newly created or already restrictive.
		_ = os.Chmod(name, 0o600)
	}
}

func sqliteDSN(path string) string {
	// Pragmas are set via DSN so they apply to every connection opened by
	// database/sql (connection-specific PRAGMAs).
	pragmas := []string{
		"busy_timeout(5000)",
		"journal_mode(WAL)",
		"foreign_keys(ON)",
		"synchronous(NORMAL)",
	}
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}

	// Use net/url to escape the path and query. EscapedPath preserves slashes
	// while encoding spaces, '?', '#', and other special characters.
	escapedPath := (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()
	return "file:" + escapedPath + "?" + q.Encode()
}
