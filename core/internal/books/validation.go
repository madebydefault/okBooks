package books

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var isbnPattern = regexp.MustCompile(`^[0-9]{9}[0-9X]$|^[0-9]{13}$`)

func NormalizeISBN(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ToUpper(s)
	return s
}

func ValidateISBN(isbn string) error {
	if isbn == "" {
		return fmt.Errorf("%w: isbn is required", ErrInvalidInput)
	}
	if !isbnPattern.MatchString(isbn) {
		return fmt.Errorf("%w: isbn must be a valid ISBN-10 or ISBN-13", ErrInvalidInput)
	}
	return nil
}

// GenreToDirName converts a genre label to a safe snake_case directory name.
// It returns an error if the result is empty.
func GenreToDirName(genre string) (string, error) {
	s := strings.TrimSpace(strings.ToLower(genre))
	if s == "" {
		return "", fmt.Errorf("%w: genre is required", ErrInvalidInput)
	}

	var b strings.Builder
	underscore := false
	for _, r := range s {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlphaNum {
			b.WriteRune(r)
			underscore = false
			continue
		}
		if !underscore {
			b.WriteByte('_')
			underscore = true
		}
	}

	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "", fmt.Errorf("%w: genre must contain letters or numbers", ErrInvalidInput)
	}
	// Defensive: ensure no path separators or traversal.
	if strings.Contains(out, "/") || strings.Contains(out, "\\") || strings.Contains(out, "..") {
		return "", fmt.Errorf("%w: genre contains invalid characters", ErrInvalidInput)
	}
	return out, nil
}

func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	return nil
}

func ParseYear(raw string) (*int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: year must be a number", ErrInvalidInput)
	}
	if v < 0 || v > 9999 {
		return nil, fmt.Errorf("%w: year is out of range", ErrInvalidInput)
	}
	return &v, nil
}

func ParsePages(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("%w: pages is required", ErrInvalidInput)
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%w: pages must be a number", ErrInvalidInput)
	}
	if v <= 0 {
		return 0, fmt.Errorf("%w: pages must be greater than 0", ErrInvalidInput)
	}
	return v, nil
}

func NormalizeColor(c string) string {
	return strings.TrimSpace(c)
}

// SanitizeFileExt extracts and validates a file extension from a filename.
// It preserves the original extension (lowercased) and rejects unsafe values.
func SanitizeFileExt(filename string) (string, error) {
	base := filepath.Base(strings.TrimSpace(filename))
	if base == "" || base == "." || base == ".." {
		return "", fmt.Errorf("%w: file name is invalid", ErrInvalidInput)
	}
	ext := strings.ToLower(filepath.Ext(base))
	if ext == "" || ext == "." {
		return "", fmt.Errorf("%w: file must have an extension", ErrInvalidInput)
	}
	// Allow only letters/digits in the extension (plus leading dot).
	for i, r := range ext {
		if i == 0 {
			continue // '.'
		}
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return "", fmt.Errorf("%w: file extension contains invalid characters", ErrInvalidInput)
		}
	}
	return ext, nil
}
