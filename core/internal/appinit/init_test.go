package appinit

import (
	"os"
	"path/filepath"
	"testing"

	"server/internal/config"
)

func TestEnsureRuntimeDirs_CreatesMissing(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "customdb", "okbook.db")
	cfg := config.Config{
		Storage:  config.StorageConfig{Dir: filepath.Join(root, "storage")},
		Database: config.DatabaseConfig{Path: dbPath},
	}

	if err := EnsureRuntimeDirs(cfg); err != nil {
		t.Fatalf("EnsureRuntimeDirs() error: %v", err)
	}

	wantDirs := []string{cfg.Storage.Dir, filepath.Dir(dbPath)}
	for _, dir := range wantDirs {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("stat %q: %v", dir, err)
		}
		if !info.IsDir() {
			t.Fatalf("%q is not a directory", dir)
		}
	}
}

func TestEnsureRuntimeDirs_ExistingDirsOk(t *testing.T) {
	root := t.TempDir()
	storage := filepath.Join(root, "storage")
	dbDir := filepath.Join(root, "db")
	if err := os.MkdirAll(storage, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		Storage:  config.StorageConfig{Dir: storage},
		Database: config.DatabaseConfig{Path: filepath.Join(dbDir, "okbook.db")},
	}
	if err := EnsureRuntimeDirs(cfg); err != nil {
		t.Fatalf("EnsureRuntimeDirs() error: %v", err)
	}
}

func TestEnsureRuntimeDirs_PathIsFile(t *testing.T) {
	root := t.TempDir()
	storageFile := filepath.Join(root, "storage")
	if err := os.WriteFile(storageFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		Storage:  config.StorageConfig{Dir: storageFile},
		Database: config.DatabaseConfig{Path: filepath.Join(root, "db", "okbook.db")},
	}
	if err := EnsureRuntimeDirs(cfg); err == nil {
		t.Fatal("expected error when storage path is a file")
	}
}
