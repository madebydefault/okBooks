package books

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// BookFilePath builds the destination path for a book file and ensures it is
// inside storageDir. genreDirName and isbn must already be sanitized.
func BookFilePath(storageDir, genreDirName, isbn, ext string) (string, error) {
	if filepath.IsAbs(genreDirName) || genreDirName == "." || genreDirName == ".." {
		return "", fmt.Errorf("invalid genre directory name")
	}
	if strings.Contains(genreDirName, "/") || strings.Contains(genreDirName, "\\") {
		return "", fmt.Errorf("invalid genre directory name")
	}
	if strings.TrimSpace(isbn) == "" || strings.Contains(isbn, "/") || strings.Contains(isbn, "\\") {
		return "", fmt.Errorf("invalid isbn")
	}
	if ext == "" || !strings.HasPrefix(ext, ".") {
		return "", fmt.Errorf("invalid file extension")
	}

	base := filepath.Clean(storageDir)
	dir := filepath.Join(base, genreDirName)
	filename := isbn + ext
	full := filepath.Join(dir, filename)

	// Ensure the final path is within the storage directory.
	rel, err := filepath.Rel(base, full)
	if err != nil {
		return "", fmt.Errorf("resolve storage path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid storage path")
	}
	return full, nil
}

func EnsureGenreDir(storageDir, genreDirName string) (string, error) {
	dir := filepath.Join(filepath.Clean(storageDir), genreDirName)
	rel, err := filepath.Rel(filepath.Clean(storageDir), dir)
	if err != nil {
		return "", fmt.Errorf("resolve genre directory: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid genre directory")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create genre directory: %w", err)
	}
	return dir, nil
}

// SaveFileAtomic writes src to a temp file in dir then links it to dst.
// The link step fails if dst already exists, preventing concurrent uploads from
// overwriting each other. On failure it cleans up the temp file and does not
// leave an incomplete destination file.
func SaveFileAtomic(src io.Reader, dir, dst string) error {
	tmp, err := os.CreateTemp(dir, ".upload-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write uploaded file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Link(tmpName, dst); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("book file already exists: %w", os.ErrExist)
		}
		return fmt.Errorf("store uploaded file: %w", err)
	}
	// Temp file is no longer needed; destination now owns the content.
	_ = os.Remove(tmpName)
	cleanup = false
	return nil
}

func RemoveFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
