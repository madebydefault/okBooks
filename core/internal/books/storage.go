package books

import (
	"errors"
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

	rel, err := filepath.Rel(base, full)
	if err != nil {
		return "", fmt.Errorf("resolve storage path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid storage path")
	}
	return full, nil
}

func BookRelativePath(genreDirName, isbn, ext string) (string, error) {
	if filepath.IsAbs(genreDirName) || genreDirName == "." || genreDirName == ".." {
		return "", fmt.Errorf("invalid genre directory name")
	}
	if strings.Contains(genreDirName, "/") || strings.Contains(genreDirName, "\\") || strings.Contains(genreDirName, "..") {
		return "", fmt.Errorf("invalid genre directory name")
	}
	if strings.TrimSpace(isbn) == "" || strings.Contains(isbn, "/") || strings.Contains(isbn, "\\") || strings.Contains(isbn, "..") {
		return "", fmt.Errorf("invalid isbn")
	}
	if ext == "" || !strings.HasPrefix(ext, ".") || strings.Contains(ext, "/") || strings.Contains(ext, "\\") {
		return "", fmt.Errorf("invalid file extension")
	}
	rel := filepath.ToSlash(filepath.Join(genreDirName, isbn+ext))
	if rel == "." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid relative path")
	}
	return rel, nil
}

func TrashDir(storageDir string) string {
	clean := filepath.Clean(storageDir)
	return filepath.Join(filepath.Dir(clean), ".trash")
}

func ResolvePathWithin(base, relPath string) (string, error) {
	cleanBase := filepath.Clean(base)
	cleanRel := filepath.Clean(filepath.FromSlash(strings.TrimSpace(relPath)))
	if cleanRel == "." || cleanRel == "" {
		return "", fmt.Errorf("invalid relative path")
	}
	if filepath.IsAbs(cleanRel) || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid relative path")
	}
	full := filepath.Join(cleanBase, cleanRel)
	rel, err := filepath.Rel(cleanBase, full)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid relative path")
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

// MoveFile moves a file identified by relPath from srcBase to dstBase while
// preserving the relative directory structure. It refuses to overwrite an
// existing destination file.
func MoveFile(srcBase, dstBase, relPath string) error {
	src, err := ResolvePathWithin(srcBase, relPath)
	if err != nil {
		return fmt.Errorf("resolve source path: %w", err)
	}
	dst, err := ResolvePathWithin(dstBase, relPath)
	if err != nil {
		return fmt.Errorf("resolve destination path: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	// Prevent accidental overwriting.
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("destination already exists: %w", os.ErrExist)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check destination: %w", err)
	}

	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("move file: %w", err)
	}
	return nil
}

// FileExists reports whether path exists and is not a directory.
func FileExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if err == nil {
		return !info.IsDir(), nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// MoveFileRel moves a file from srcRel to dstRel. Bases may differ.
// It refuses to overwrite an existing destination file.
func MoveFileRel(srcBase, srcRel, dstBase, dstRel string) error {
	src, err := ResolvePathWithin(srcBase, srcRel)
	if err != nil {
		return fmt.Errorf("resolve source path: %w", err)
	}
	dst, err := ResolvePathWithin(dstBase, dstRel)
	if err != nil {
		return fmt.Errorf("resolve destination path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("destination already exists: %w", os.ErrExist)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check destination: %w", err)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("move file: %w", err)
	}
	return nil
}
