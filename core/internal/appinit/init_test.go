package appinit

import (
	"os"
	"path/filepath"
	"testing"

	"server/internal/config"
)

func TestEnsureRuntimeDirs_CreatesMissing(t *testing.T) {
	root := t.TempDir()
	cfg := config.Config{
		Storage: config.StorageConfig{Dir: filepath.Join(root, "storage")},
		Data:    config.DataConfig{Dir: filepath.Join(root, "data")},
	}

	if err := EnsureRuntimeDirs(cfg); err != nil {
		t.Fatalf("EnsureRuntimeDirs() error: %v", err)
	}

	for _, dir := range []string{cfg.Storage.Dir, cfg.Data.Dir} {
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
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(storage, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		Storage: config.StorageConfig{Dir: storage},
		Data:    config.DataConfig{Dir: data},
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
		Storage: config.StorageConfig{Dir: storageFile},
		Data:    config.DataConfig{Dir: filepath.Join(root, "data")},
	}
	if err := EnsureRuntimeDirs(cfg); err == nil {
		t.Fatal("expected error when storage path is a file")
	}
}
