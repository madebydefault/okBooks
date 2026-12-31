package books

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxUploadSize = 200 << 20 // 200 MB

type Handler struct {
	Repo       *Repository
	StorageDir string
	TrashDir   string
}

func NewHandler(repo *Repository, storageDir string) *Handler {
	return &Handler{Repo: repo, StorageDir: storageDir, TrashDir: TrashDir(storageDir)}
}

type uploadResponse struct {
	Message string `json:"message"`
	Book    Book   `json:"book"`
}

type listResponse struct {
	Books []Book `json:"books"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		logBookOp(slog.LevelError, "UPLOAD", "", "", "FAILED", "invalid upload request")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid upload request. Check the form data and file size."})
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	name := strings.TrimSpace(r.FormValue("name"))
	note := r.FormValue("note")
	yearRaw := r.FormValue("year")
	genre := strings.TrimSpace(r.FormValue("genre"))
	color := NormalizeColor(r.FormValue("color"))
	isbnRaw := r.FormValue("isbn")
	pagesRaw := r.FormValue("pages")

	if err := ValidateName(name); err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbnRaw, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	genreDir, err := GenreToDirName(genre)
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbnRaw, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	isbn := NormalizeISBN(isbnRaw)
	if err := ValidateISBN(isbn); err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	year, err := ParseYear(yearRaw)
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	pages, err := ParsePages(pagesRaw)
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", "book file is required")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "A book file is required."})
		return
	}
	defer file.Close()

	if header == nil || header.Size <= 0 {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", "uploaded file is empty")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "The uploaded file is empty."})
		return
	}

	ext, err := SanitizeFileExt(header.Filename)
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	// Prevent duplicates before storing the file.
	exists, err := h.Repo.ExistsByISBN(r.Context(), isbn)
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", "database error while checking duplicates")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not check existing books."})
		return
	}
	if exists {
		logBookOp(slog.LevelWarn, "UPLOAD", name, isbn, "WARNING", "duplicate ISBN")
		writeJSON(w, http.StatusConflict, errorResponse{Error: "A book with this ISBN already exists."})
		return
	}

	dir, err := EnsureGenreDir(h.StorageDir, genreDir)
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", "could not prepare storage directory")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not prepare storage for the book."})
		return
	}

	dst, err := BookFilePath(h.StorageDir, genreDir, isbn, ext)
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", "invalid storage path")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid book storage path."})
		return
	}

	relPath, err := BookRelativePath(genreDir, isbn, ext)
	if err != nil {
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", "invalid storage path")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid book storage path."})
		return
	}

	if err := SaveFileAtomic(file, dir, dst); err != nil {
		if errors.Is(err, os.ErrExist) {
			logBookOp(slog.LevelWarn, "UPLOAD", name, isbn, "WARNING", "book file already exists")
			writeJSON(w, http.StatusConflict, errorResponse{Error: "A book with this ISBN already exists."})
			return
		}
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", "could not store uploaded file")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not store the uploaded file."})
		return
	}

	book, err := h.Repo.Create(r.Context(), UploadInput{
		Name:     name,
		Note:     note,
		Year:     year,
		Genre:    genre,
		Color:    color,
		ISBN:     isbn,
		Pages:    pages,
		FilePath: relPath,
	})
	if err != nil {
		// Avoid filesystem/db inconsistency.
		if removeErr := RemoveFile(dst); removeErr != nil {
			slog.Warn("cleanup uploaded file after db failure", "op", "UPLOAD", "book", name, "isbn", isbn, "status", "WARNING", "reason", removeErr.Error())
		}
		if errors.Is(err, ErrDuplicateISBN) {
			logBookOp(slog.LevelWarn, "UPLOAD", name, isbn, "WARNING", "duplicate ISBN")
			writeJSON(w, http.StatusConflict, errorResponse{Error: "A book with this ISBN already exists."})
			return
		}
		logBookOp(slog.LevelError, "UPLOAD", name, isbn, "FAILED", "database error while saving book")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not save the book information."})
		return
	}

	logBookOp(slog.LevelInfo, "UPLOAD", book.Name, book.ISBN, "SUCCESS", "")
	writeJSON(w, http.StatusCreated, uploadResponse{
		Message: "Book uploaded successfully and is ready to read.",
		Book:    book,
	})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.Repo.List(r.Context())
	if err != nil {
		slog.Error("list books failed", "op", "LIST", "status", "FAILED", "reason", err.Error())
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not load books."})
		return
	}
	writeJSON(w, http.StatusOK, listResponse{Books: items})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		logBookOp(slog.LevelError, "DELETE", "", "", "FAILED", "invalid book id")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid book id."})
		return
	}

	book, err := h.Repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			logBookOp(slog.LevelError, "DELETE", "", "", "FAILED", "book not found")
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "Book not found."})
			return
		}
		logBookOp(slog.LevelError, "DELETE", "", "", "FAILED", "database error while loading book")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not load book."})
		return
	}
	if book.IsDeleted {
		logBookOp(slog.LevelWarn, "DELETE", book.Name, book.ISBN, "WARNING", "book is already deleted")
		writeJSON(w, http.StatusConflict, errorResponse{Error: "Book is already deleted."})
		return
	}
	if strings.TrimSpace(book.FilePath) == "" {
		logBookOp(slog.LevelError, "DELETE", book.Name, book.ISBN, "FAILED", "book file location is unknown")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Book file location is unknown."})
		return
	}

	if err := MoveFile(h.StorageDir, h.TrashDir, book.FilePath); err != nil {
		if errors.Is(err, os.ErrExist) {
			logBookOp(slog.LevelError, "DELETE", book.Name, book.ISBN, "FAILED", "trashed file already exists")
			writeJSON(w, http.StatusConflict, errorResponse{Error: "A trashed file already exists for this book."})
			return
		}
		logBookOp(slog.LevelError, "DELETE", book.Name, book.ISBN, "FAILED", "could not move book file to trash")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not move book file to trash."})
		return
	}

	deletedAt := time.Now().UTC().Format(time.RFC3339)
	if err := h.Repo.SoftDelete(r.Context(), id, deletedAt); err != nil {
		// Try to restore the file so DB and filesystem stay consistent.
		if rbErr := MoveFile(h.TrashDir, h.StorageDir, book.FilePath); rbErr != nil {
			slog.Warn("rollback move after delete db failure", "op", "DELETE", "book", book.Name, "isbn", book.ISBN, "status", "WARNING", "reason", rbErr.Error())
		}
		if errors.Is(err, ErrNotFound) {
			logBookOp(slog.LevelWarn, "DELETE", book.Name, book.ISBN, "WARNING", "book is already deleted")
			writeJSON(w, http.StatusConflict, errorResponse{Error: "Book is already deleted."})
			return
		}
		logBookOp(slog.LevelError, "DELETE", book.Name, book.ISBN, "FAILED", "database error while deleting book")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not delete book."})
		return
	}

	logBookOp(slog.LevelInfo, "DELETE", book.Name, book.ISBN, "SUCCESS", "")
	writeJSON(w, http.StatusOK, map[string]string{"message": "Book moved to trash."})
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		logBookOp(slog.LevelError, "EDIT", "", "", "FAILED", "invalid book id")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid book id."})
		return
	}

	existing, err := h.Repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			logBookOp(slog.LevelError, "EDIT", "", "", "FAILED", "book not found")
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "Book not found."})
			return
		}
		logBookOp(slog.LevelError, "EDIT", "", "", "FAILED", "database error while loading book")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not load book."})
		return
	}
	if existing.IsDeleted {
		logBookOp(slog.LevelWarn, "EDIT", existing.Name, existing.ISBN, "WARNING", "book is deleted")
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "Book not found."})
		return
	}
	if strings.TrimSpace(existing.FilePath) == "" {
		logBookOp(slog.LevelError, "EDIT", existing.Name, existing.ISBN, "FAILED", "book file location is unknown")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Book file location is unknown."})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		logBookOp(slog.LevelError, "EDIT", existing.Name, existing.ISBN, "FAILED", "invalid upload request")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid upload request. Check the form data and file size."})
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	name := strings.TrimSpace(r.FormValue("name"))
	note := r.FormValue("note")
	yearRaw := r.FormValue("year")
	genre := strings.TrimSpace(r.FormValue("genre"))
	color := NormalizeColor(r.FormValue("color"))
	isbnRaw := r.FormValue("isbn")
	pagesRaw := r.FormValue("pages")

	if err := ValidateName(name); err != nil {
		logBookOp(slog.LevelError, "EDIT", name, isbnRaw, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	genreDir, err := GenreToDirName(genre)
	if err != nil {
		logBookOp(slog.LevelError, "EDIT", name, isbnRaw, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	isbn := NormalizeISBN(isbnRaw)
	if err := ValidateISBN(isbn); err != nil {
		logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	year, err := ParseYear(yearRaw)
	if err != nil {
		logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}
	pages, err := ParsePages(pagesRaw)
	if err != nil {
		logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", err.Error())
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	exists, err := h.Repo.ExistsByISBNExcludingID(r.Context(), isbn, id)
	if err != nil {
		logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "database error while checking duplicates")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not check existing books."})
		return
	}
	if exists {
		logBookOp(slog.LevelWarn, "EDIT", name, isbn, "WARNING", "duplicate ISBN")
		writeJSON(w, http.StatusConflict, errorResponse{Error: "A book with this ISBN already exists."})
		return
	}

	file, header, fileErr := r.FormFile("file")
	hasNewFile := false
	if fileErr == nil {
		defer file.Close()
		if header != nil && header.Size > 0 {
			hasNewFile = true
		} else if header != nil && strings.TrimSpace(header.Filename) != "" {
			logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "uploaded file is empty")
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "The uploaded file is empty."})
			return
		}
		// Empty file input (no filename, size 0) is treated as no replacement.
	} else if !errors.Is(fileErr, http.ErrMissingFile) {
		logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "invalid uploaded file")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid uploaded file."})
		return
	}

	oldRel := existing.FilePath
	oldExt := strings.ToLower(filepath.Ext(oldRel))
	if oldExt == "" {
		logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "existing book file path is invalid")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Book file location is invalid."})
		return
	}

	newExt := oldExt
	if hasNewFile {
		newExt, err = SanitizeFileExt(header.Filename)
		if err != nil {
			logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", err.Error())
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
			return
		}
	}

	newRel, err := BookRelativePath(genreDir, isbn, newExt)
	if err != nil {
		logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "invalid book storage path")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid book storage path."})
		return
	}

	cleanupNew := ""
	backupPath := ""
	oldRemoved := false

	if hasNewFile {
		targetDir, err := EnsureGenreDir(h.StorageDir, genreDir)
		if err != nil {
			logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "could not prepare storage directory")
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not prepare storage for the book."})
			return
		}
		targetFull, err := ResolvePathWithin(h.StorageDir, newRel)
		if err != nil {
			logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "invalid book storage path")
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid book storage path."})
			return
		}

		if newRel == oldRel {
			// Replace in place: keep backup until DB update succeeds.
			backupFile, err := os.CreateTemp(targetDir, ".backup-*.tmp")
			if err != nil {
				logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "could not prepare backup file")
				writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not update the book file."})
				return
			}
			backupPath = backupFile.Name()
			backupFile.Close()
			_ = os.Remove(backupPath)
			if err := os.Rename(targetFull, backupPath); err != nil {
				logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "could not back up existing book file")
				writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not update the book file."})
				return
			}
			if err := SaveFileAtomic(file, targetDir, targetFull); err != nil {
				_ = os.Rename(backupPath, targetFull)
				logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "could not store uploaded file")
				writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not store the uploaded file."})
				return
			}
		} else {
			// Save new file at new location, keep old file until DB update succeeds.
			if err := SaveFileAtomic(file, targetDir, targetFull); err != nil {
				if errors.Is(err, os.ErrExist) {
					logBookOp(slog.LevelWarn, "EDIT", name, isbn, "WARNING", "book file already exists")
					writeJSON(w, http.StatusConflict, errorResponse{Error: "A book file already exists at the target location."})
					return
				}
				logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "could not store uploaded file")
				writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not store the uploaded file."})
				return
			}
			cleanupNew = targetFull
		}
	} else if newRel != oldRel {
		// No new file, but path changed (genre/ISBN changed): move existing file.
		if _, err := EnsureGenreDir(h.StorageDir, genreDir); err != nil {
			logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "could not prepare storage directory")
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not prepare storage for the book."})
			return
		}
		if err := MoveFileRel(h.StorageDir, oldRel, h.StorageDir, newRel); err != nil {
			if errors.Is(err, os.ErrExist) {
				logBookOp(slog.LevelWarn, "EDIT", name, isbn, "WARNING", "target book file already exists")
				writeJSON(w, http.StatusConflict, errorResponse{Error: "A book file already exists at the target location."})
				return
			}
			logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "could not move book file")
			writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not move the book file."})
			return
		}
	}

	if err := h.Repo.Update(r.Context(), id, UpdateInput{
		Name:     name,
		Note:     note,
		Year:     year,
		Genre:    genre,
		Color:    color,
		ISBN:     isbn,
		Pages:    pages,
		FilePath: newRel,
	}); err != nil {
		// Roll back filesystem changes.
		if backupPath != "" {
			// Replacement in place: remove new file, restore backup.
			targetFull, _ := ResolvePathWithin(h.StorageDir, newRel)
			if targetFull != "" {
				_ = RemoveFile(targetFull)
			}
			if rbErr := os.Rename(backupPath, targetFull); rbErr != nil {
				slog.Warn("rollback edited book file failed", "op", "EDIT", "book", name, "isbn", isbn, "status", "WARNING", "reason", rbErr.Error())
			}
		} else if cleanupNew != "" {
			_ = RemoveFile(cleanupNew)
		} else if !hasNewFile && newRel != oldRel {
			if rbErr := MoveFileRel(h.StorageDir, newRel, h.StorageDir, oldRel); rbErr != nil {
				slog.Warn("rollback moved book file failed", "op", "EDIT", "book", name, "isbn", isbn, "status", "WARNING", "reason", rbErr.Error())
			}
		}

		if errors.Is(err, ErrNotFound) {
			logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "book not found")
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "Book not found."})
			return
		}
		if errors.Is(err, ErrDuplicateISBN) {
			logBookOp(slog.LevelWarn, "EDIT", name, isbn, "WARNING", "duplicate ISBN")
			writeJSON(w, http.StatusConflict, errorResponse{Error: "A book with this ISBN already exists."})
			return
		}
		logBookOp(slog.LevelError, "EDIT", name, isbn, "FAILED", "database error while updating book")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not update the book."})
		return
	}

	// DB committed. Clean up old files that are no longer referenced.
	if backupPath != "" {
		if err := os.Remove(backupPath); err != nil && !os.IsNotExist(err) {
			slog.Warn("remove old backup file after edit failed", "op", "EDIT", "book", name, "isbn", isbn, "status", "WARNING", "reason", err.Error())
		}
		oldRemoved = true
	}
	if hasNewFile && newRel != oldRel {
		oldFull, err := ResolvePathWithin(h.StorageDir, oldRel)
		if err == nil {
			if err := RemoveFile(oldFull); err != nil {
				slog.Warn("remove old book file after edit failed", "op", "EDIT", "book", name, "isbn", isbn, "status", "WARNING", "reason", err.Error())
			} else {
				oldRemoved = true
			}
		} else {
			slog.Warn("resolve old book file for cleanup failed", "op", "EDIT", "book", name, "isbn", isbn, "status", "WARNING", "reason", err.Error())
		}
	}
	_ = oldRemoved

	updated := existing
	updated.Name = name
	updated.Note = strings.TrimSpace(note)
	updated.Year = year
	updated.Genre = strings.TrimSpace(genre)
	updated.Color = color
	updated.ISBN = isbn
	updated.Pages = pages
	updated.FilePath = newRel

	changes := make([]string, 0, 8)
	if existing.Name != name { changes = append(changes, "name") }
	if strings.TrimSpace(existing.Note) != strings.TrimSpace(note) { changes = append(changes, "note") }
	switch {
	case existing.Year == nil && year == nil:
	case existing.Year != nil && year != nil && *existing.Year == *year:
	default:
		changes = append(changes, "year")
	}
	if existing.Genre != strings.TrimSpace(genre) { changes = append(changes, "genre") }
	if NormalizeColor(existing.Color) != color { changes = append(changes, "color") }
	if existing.ISBN != isbn { changes = append(changes, "isbn") }
	if existing.Pages != pages { changes = append(changes, "pages") }
	if hasNewFile { changes = append(changes, "file") }
	changed := strings.Join(changes, ", ")
	if changed == "" { changed = "none" }

	slog.Info("book operation", "op", "EDIT", "book", updated.Name, "isbn", updated.ISBN, "changed", changed, "status", "SUCCESS")
	writeJSON(w, http.StatusOK, uploadResponse{Message: "Book updated successfully.", Book: updated})
}

func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		logBookOp(slog.LevelError, "DOWNLOAD", "", "", "FAILED", "invalid book id")
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid book id."})
		return
	}

	book, err := h.Repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			logBookOp(slog.LevelError, "DOWNLOAD", "", "", "FAILED", "book not found")
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "Book not found."})
			return
		}
		logBookOp(slog.LevelError, "DOWNLOAD", "", "", "FAILED", "database error while loading book")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not load book."})
		return
	}
	if book.IsDeleted {
		logBookOp(slog.LevelWarn, "DOWNLOAD", book.Name, book.ISBN, "WARNING", "book is deleted")
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "Book not found."})
		return
	}
	if strings.TrimSpace(book.FilePath) == "" {
		logBookOp(slog.LevelError, "DOWNLOAD", book.Name, book.ISBN, "FAILED", "book file location is unknown")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Book file is not available."})
		return
	}

	fullPath, err := ResolvePathWithin(h.StorageDir, book.FilePath)
	if err != nil {
		logBookOp(slog.LevelError, "DOWNLOAD", book.Name, book.ISBN, "FAILED", "invalid book file path")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Book file is not available."})
		return
	}

	f, err := os.Open(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			logBookOp(slog.LevelError, "DOWNLOAD", book.Name, book.ISBN, "FAILED", "book file not found")
			writeJSON(w, http.StatusNotFound, errorResponse{Error: "Book file not found."})
			return
		}
		logBookOp(slog.LevelError, "DOWNLOAD", book.Name, book.ISBN, "FAILED", "book file cannot be accessed")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Book file cannot be accessed."})
		return
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		logBookOp(slog.LevelError, "DOWNLOAD", book.Name, book.ISBN, "FAILED", "book file cannot be accessed")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Book file cannot be accessed."})
		return
	}
	if stat.IsDir() {
		logBookOp(slog.LevelError, "DOWNLOAD", book.Name, book.ISBN, "FAILED", "book file is invalid")
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Book file is not available."})
		return
	}

	ext := strings.ToLower(filepath.Ext(book.FilePath))
	downloadName := book.ISBN + ext
	if strings.TrimSpace(book.ISBN) == "" {
		downloadName = "book" + ext
	}
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", downloadName))
	w.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))

	http.ServeContent(w, r, downloadName, stat.ModTime(), f)
	logBookOp(slog.LevelInfo, "DOWNLOAD", book.Name, book.ISBN, "SUCCESS", "")
}

func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	items, err := h.Repo.List(r.Context())
	if err != nil {
		slog.Error("export books failed", "op", "EXPORT", "status", "FAILED", "reason", err.Error())
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not export books."})
		return
	}

	filename := "okbooks-export-" + time.Now().UTC().Format("2006-01-02") + ".json"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(items); err != nil {
		slog.Error("write export response failed", "op", "EXPORT", "status", "FAILED", "reason", err.Error())
	}
}

func logBookOp(level slog.Level, op, book, isbn, status, reason string) {
	args := []any{"op", op, "book", book, "isbn", isbn, "status", status}
	if reason != "" {
		args = append(args, "reason", reason)
	}
	slog.Log(context.Background(), level, "book operation", args...)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write json response failed", "status", "FAILED", "reason", err.Error())
	}
}
