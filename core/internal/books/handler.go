package books

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

const maxUploadSize = 200 << 20 // 200 MB

type Handler struct {
	Repo       *Repository
	StorageDir string
}

func NewHandler(repo *Repository, storageDir string) *Handler {
	return &Handler{Repo: repo, StorageDir: storageDir}
}

type uploadResponse struct {
	Message string `json:"message"`
	Book    Book   `json:"book"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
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
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	genreDir, err := GenreToDirName(genre)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	isbn := NormalizeISBN(isbnRaw)
	if err := ValidateISBN(isbn); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	year, err := ParseYear(yearRaw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	pages, err := ParsePages(pagesRaw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "A book file is required."})
		return
	}
	defer file.Close()

	if header == nil || header.Size <= 0 {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "The uploaded file is empty."})
		return
	}

	ext, err := SanitizeFileExt(header.Filename)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
		return
	}

	// Prevent duplicates before storing the file.
	exists, err := h.Repo.ExistsByISBN(r.Context(), isbn)
	if err != nil {
		log.Printf("check duplicate isbn %q: %v", isbn, err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not check existing books."})
		return
	}
	if exists {
		writeJSON(w, http.StatusConflict, errorResponse{Error: "A book with this ISBN already exists."})
		return
	}

	dir, err := EnsureGenreDir(h.StorageDir, genreDir)
	if err != nil {
		log.Printf("ensure genre dir %q: %v", genreDir, err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not prepare storage for the book."})
		return
	}

	dst, err := BookFilePath(h.StorageDir, genreDir, isbn, ext)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "Invalid book storage path."})
		return
	}

	if err := SaveFileAtomic(file, dir, dst); err != nil {
		if errors.Is(err, os.ErrExist) {
			writeJSON(w, http.StatusConflict, errorResponse{Error: "A book with this ISBN already exists."})
			return
		}
		log.Printf("store book file %q: %v", dst, err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not store the uploaded file."})
		return
	}

	book, err := h.Repo.Create(r.Context(), UploadInput{
		Name:  name,
		Note:  note,
		Year:  year,
		Genre: genre,
		Color: color,
		ISBN:  isbn,
		Pages: pages,
	})
	if err != nil {
		// Avoid filesystem/db inconsistency.
		if removeErr := RemoveFile(dst); removeErr != nil {
			log.Printf("cleanup stored file after db failure %q: %v", dst, removeErr)
		}
		if errors.Is(err, ErrDuplicateISBN) {
			writeJSON(w, http.StatusConflict, errorResponse{Error: "A book with this ISBN already exists."})
			return
		}
		log.Printf("insert book isbn=%q: %v", isbn, err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not save the book information."})
		return
	}

	writeJSON(w, http.StatusCreated, uploadResponse{
		Message: "Book uploaded successfully and is ready to read.",
		Book:    book,
	})
}

type listResponse struct {
	Books []Book `json:"books"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.Repo.List(r.Context())
	if err != nil {
		log.Printf("list books: %v", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not load books."})
		return
	}
	writeJSON(w, http.StatusOK, listResponse{Books: items})
}

func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	items, err := h.Repo.List(r.Context())
	if err != nil {
		log.Printf("export books: %v", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "Could not export books."})
		return
	}

	filename := "okbooks-export-" + time.Now().UTC().Format("2006-01-02") + ".json"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(items); err != nil {
		log.Printf("write export response: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json response: %v", err)
	}
}
