DROP INDEX IF EXISTS idx_books_genre_id;
DROP INDEX IF EXISTS idx_books_isbn;
CREATE UNIQUE INDEX IF NOT EXISTS idx_books_isbn ON books(isbn);
ALTER TABLE books DROP COLUMN genre_id;
