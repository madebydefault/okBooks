package books

import "errors"

var (
	ErrDuplicateISBN  = errors.New("a book with this ISBN already exists")
	ErrNotFound       = errors.New("book not found")
	ErrInvalidInput   = errors.New("invalid input")
)

type Book struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Note         string  `json:"note"`
	Year         *int    `json:"year"`
	Genre        string  `json:"genre"`
	IsFinished   bool    `json:"is_finished"`
	IsPinned     bool    `json:"is_pinned"`
	Color        string  `json:"color"`
	ISBN         string  `json:"isbn"`
	Shelf        string  `json:"shelf"`
	Pages        int     `json:"pages"`
	UploadedDate string  `json:"uploaded_date"`
	IsDeleted    bool    `json:"is_deleted"`
	DeletedAt    *string `json:"deleted_at"`
	FilePath     string  `json:"file_path"`
}

type UploadInput struct {
	Name     string
	Note     string
	Year     *int
	Genre    string
	Color    string
	ISBN     string
	Pages    int
	FilePath string
}

type UpdateInput struct {
	Name     string
	Note     string
	Year     *int
	Genre    string
	Color    string
	ISBN     string
	Pages    int
	FilePath string
}
