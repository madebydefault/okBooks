CREATE TABLE IF NOT EXISTS books (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL,
    note TEXT,
    year INTEGER,
    genre TEXT,
    genre_id TEXT,
    is_finished INTEGER NOT NULL DEFAULT 0,
    is_pinned INTEGER NOT NULL DEFAULT 0,
    color TEXT,
    isbn TEXT,
    shelf TEXT,
    pages INTEGER,
    uploaded_date TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_books_genre_id ON books(genre_id);
CREATE INDEX IF NOT EXISTS idx_books_uploaded_date ON books(uploaded_date);
CREATE INDEX IF NOT EXISTS idx_books_isbn ON books(isbn);
CREATE INDEX IF NOT EXISTS idx_books_pinned ON books(is_pinned);
