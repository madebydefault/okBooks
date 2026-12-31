package books

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Repository struct {
	DB *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{DB: db}
}

func (r *Repository) ExistsByISBN(ctx context.Context, isbn string) (bool, error) {
	var id int64
	err := r.DB.QueryRowContext(ctx, `SELECT id FROM books WHERE isbn = ? LIMIT 1`, isbn).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check isbn exists: %w", err)
	}
	return true, nil
}

func (r *Repository) List(ctx context.Context) ([]Book, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id, name, note, year, genre, is_finished, is_pinned, color, isbn, shelf, pages, uploaded_date
		FROM books
		ORDER BY id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list books: %w", err)
	}
	defer rows.Close()

	books := make([]Book, 0)
	for rows.Next() {
		var b Book
		var note sql.NullString
		var year sql.NullInt64
		var color sql.NullString
		var shelf sql.NullString
		var isFinished, isPinned int
		if err := rows.Scan(&b.ID, &b.Name, &note, &year, &b.Genre, &isFinished, &isPinned, &color, &b.ISBN, &shelf, &b.Pages, &b.UploadedDate); err != nil {
			return nil, fmt.Errorf("scan book: %w", err)
		}
		if note.Valid {
			b.Note = note.String
		}
		if year.Valid {
			v := int(year.Int64)
			b.Year = &v
		}
		b.IsFinished = isFinished != 0
		b.IsPinned = isPinned != 0
		if color.Valid {
			b.Color = color.String
		}
		if shelf.Valid {
			b.Shelf = shelf.String
		}
		books = append(books, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate books: %w", err)
	}
	return books, nil
}

func (r *Repository) Create(ctx context.Context, in UploadInput) (Book, error) {
	uploadedDate := time.Now().UTC().Format(time.RFC3339)
	note := strings.TrimSpace(in.Note)
	name := strings.TrimSpace(in.Name)
	genre := strings.TrimSpace(in.Genre)
	color := NormalizeColor(in.Color)
	isbn := in.ISBN

	var noteVal any
	if note != "" {
		noteVal = note
	}
	var yearVal any
	if in.Year != nil {
		yearVal = *in.Year
	}
	var colorVal any
	if color != "" {
		colorVal = color
	}

	res, err := r.DB.ExecContext(ctx, `
		INSERT INTO books (name, note, year, genre, is_finished, is_pinned, color, isbn, shelf, pages, uploaded_date)
		VALUES (?, ?, ?, ?, 0, 0, ?, ?, NULL, ?, ?)
	`, name, noteVal, yearVal, genre, colorVal, isbn, in.Pages, uploadedDate)
	if err != nil {
		if isUniqueISBNErr(err) {
			return Book{}, ErrDuplicateISBN
		}
		return Book{}, fmt.Errorf("insert book: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return Book{}, fmt.Errorf("get inserted book id: %w", err)
	}

	return Book{
		ID:           id,
		Name:         name,
		Note:         note,
		Year:         in.Year,
		Genre:        genre,
		IsFinished:   false,
		IsPinned:     false,
		Color:        color,
		ISBN:         isbn,
		Pages:        in.Pages,
		UploadedDate: uploadedDate,
	}, nil
}

func isUniqueISBNErr(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") && strings.Contains(msg, "books.isbn")
}
