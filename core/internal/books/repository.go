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

func (r *Repository) ExistsByISBNExcludingID(ctx context.Context, isbn string, excludeID int64) (bool, error) {
	var id int64
	err := r.DB.QueryRowContext(ctx, `SELECT id FROM books WHERE isbn = ? AND id != ? LIMIT 1`, isbn, excludeID).Scan(&id)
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
		SELECT id, name, note, year, genre, is_finished, is_pinned, color, isbn, shelf, pages, uploaded_date, is_deleted, deleted_at, file_path
		FROM books
		WHERE is_deleted = 0
		ORDER BY id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list books: %w", err)
	}
	defer rows.Close()

	books := make([]Book, 0)
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, fmt.Errorf("scan book: %w", err)
		}
		books = append(books, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate books: %w", err)
	}
	return books, nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (Book, error) {
	row := r.DB.QueryRowContext(ctx, `
		SELECT id, name, note, year, genre, is_finished, is_pinned, color, isbn, shelf, pages, uploaded_date, is_deleted, deleted_at, file_path
		FROM books
		WHERE id = ?
	`, id)
	b, err := scanBook(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Book{}, ErrNotFound
	}
	if err != nil {
		return Book{}, fmt.Errorf("get book: %w", err)
	}
	return b, nil
}

func (r *Repository) Create(ctx context.Context, in UploadInput) (Book, error) {
	uploadedDate := time.Now().UTC().Format(time.RFC3339)
	note := strings.TrimSpace(in.Note)
	name := strings.TrimSpace(in.Name)
	genre := strings.TrimSpace(in.Genre)
	color := NormalizeColor(in.Color)
	isbn := in.ISBN
	filePath := strings.TrimSpace(in.FilePath)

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
	var filePathVal any
	if filePath != "" {
		filePathVal = filePath
	}

	res, err := r.DB.ExecContext(ctx, `
		INSERT INTO books (name, note, year, genre, is_finished, is_pinned, color, isbn, shelf, pages, uploaded_date, is_deleted, deleted_at, file_path)
		VALUES (?, ?, ?, ?, 0, 0, ?, ?, NULL, ?, ?, 0, NULL, ?)
	`, name, noteVal, yearVal, genre, colorVal, isbn, in.Pages, uploadedDate, filePathVal)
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
		IsDeleted:    false,
		DeletedAt:    nil,
		FilePath:     filePath,
	}, nil
}

func (r *Repository) Update(ctx context.Context, id int64, in UpdateInput) error {
	note := strings.TrimSpace(in.Note)
	name := strings.TrimSpace(in.Name)
	genre := strings.TrimSpace(in.Genre)
	color := NormalizeColor(in.Color)
	isbn := in.ISBN
	filePath := strings.TrimSpace(in.FilePath)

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
	var filePathVal any
	if filePath != "" {
		filePathVal = filePath
	}

	res, err := r.DB.ExecContext(ctx, `
		UPDATE books
		SET name = ?, note = ?, year = ?, genre = ?, color = ?, isbn = ?, pages = ?, file_path = ?
		WHERE id = ? AND is_deleted = 0
	`, name, noteVal, yearVal, genre, colorVal, isbn, in.Pages, filePathVal, id)
	if err != nil {
		if isUniqueISBNErr(err) {
			return ErrDuplicateISBN
		}
		return fmt.Errorf("update book: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update book rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) SoftDelete(ctx context.Context, id int64, deletedAt string) error {
	res, err := r.DB.ExecContext(ctx, `
		UPDATE books
		SET is_deleted = 1, deleted_at = ?
		WHERE id = ? AND is_deleted = 0
	`, deletedAt, id)
	if err != nil {
		return fmt.Errorf("soft delete book: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft delete rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ListDeletedExpired(ctx context.Context, cutoffUTC string) ([]Book, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT id, name, note, year, genre, is_finished, is_pinned, color, isbn, shelf, pages, uploaded_date, is_deleted, deleted_at, file_path
		FROM books
		WHERE is_deleted = 1 AND deleted_at IS NOT NULL AND deleted_at <= ?
		ORDER BY id ASC
	`, cutoffUTC)
	if err != nil {
		return nil, fmt.Errorf("list expired deleted books: %w", err)
	}
	defer rows.Close()

	books := make([]Book, 0)
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, fmt.Errorf("scan deleted book: %w", err)
		}
		books = append(books, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deleted books: %w", err)
	}
	return books, nil
}

func (r *Repository) HardDelete(ctx context.Context, id int64) error {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM books WHERE id = ? AND is_deleted = 1`, id)
	if err != nil {
		return fmt.Errorf("hard delete book: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("hard delete rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanBook(s scanner) (Book, error) {
	var b Book
	var note sql.NullString
	var year sql.NullInt64
	var color sql.NullString
	var shelf sql.NullString
	var isFinished, isPinned, isDeleted int
	var deletedAt sql.NullString
	var filePath sql.NullString
	if err := s.Scan(&b.ID, &b.Name, &note, &year, &b.Genre, &isFinished, &isPinned, &color, &b.ISBN, &shelf, &b.Pages, &b.UploadedDate, &isDeleted, &deletedAt, &filePath); err != nil {
		return Book{}, err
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
	b.IsDeleted = isDeleted != 0
	if deletedAt.Valid {
		v := deletedAt.String
		b.DeletedAt = &v
	}
	if filePath.Valid {
		b.FilePath = filePath.String
	}
	return b, nil
}

func isUniqueISBNErr(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") && strings.Contains(msg, "books.isbn")
}
