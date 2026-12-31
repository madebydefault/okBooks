package appinit

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"server/internal/config"
)

// EnsureRuntimeDirs verifies required runtime directories exist, creating them
// when missing. It is safe to call on every server start.
func EnsureRuntimeDirs(cfg config.Config) error {
	trashDir := filepath.Join(filepath.Dir(filepath.Clean(cfg.Storage.Dir)), ".trash")
	dirs := []struct {
		name string
		path string
	}{
		{name: "storage", path: cfg.Storage.Dir},
		{name: "trash", path: trashDir},
		{name: "database", path: filepath.Dir(cfg.Database.Path)},
	}

	for _, d := range dirs {
		if err := ensureDir(d.name, d.path); err != nil {
			return err
		}
	}
	return nil
}

func ensureDir(name, path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s path %q exists but is not a directory", name, path)
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("check %s dir %q: %w", name, path, err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return fmt.Errorf("create %s dir %q: %w", name, path, err)
	}
	log.Printf("created missing %s directory: %s", name, path)
	return nil
}
