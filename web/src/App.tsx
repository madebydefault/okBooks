import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import './App.css'

type Book = {
  id: number
  name: string
  note: string
  year: number | null
  genre: string
  color: string
  isbn: string
  pages: number
  is_finished?: boolean
  is_pinned?: boolean
  shelf?: string
  uploaded_date?: string
  is_deleted?: boolean
  deleted_at?: string | null
  file_path?: string
}

const COLOR_PRESETS = ['#1a1a1a', '#6b6b6b', '#b22222', '#1f4e79', '#2e6b3a', '#b56a00']

type Status = {
  type: 'idle' | 'loading' | 'success' | 'error'
  message: string
}

type BooksStatus = 'loading' | 'error' | 'ready'

type BooksResponse = {
  books?: Book[]
  error?: string
}

type UploadResponse = {
  message?: string
  error?: string
  book?: Book
}

function App() {
  const [showForm, setShowForm] = useState(false)
  const [editingBook, setEditingBook] = useState<Book | null>(null)
  const [formKey, setFormKey] = useState(0)
  const [selectedColor, setSelectedColor] = useState(COLOR_PRESETS[0])
  const [status, setStatus] = useState<Status>({ type: 'idle', message: '' })
  const [books, setBooks] = useState<Book[]>([])
  const [booksStatus, setBooksStatus] = useState<BooksStatus>('loading')
  const [booksError, setBooksError] = useState('')
  const [exportError, setExportError] = useState('')

  useEffect(() => {
    let cancelled = false

    async function loadBooks() {
      setBooksStatus('loading')
      setBooksError('')
      try {
        const response = await fetch('/api/books')
        const data = (await response.json().catch(() => null)) as BooksResponse | null

        if (!response.ok) {
          if (!cancelled) {
            setBooksStatus('error')
            setBooksError(data?.error || 'Could not load books.')
          }
          return
        }

        if (!cancelled) {
          setBooks(Array.isArray(data?.books) ? data.books : [])
          setBooksStatus('ready')
        }
      } catch {
        if (!cancelled) {
          setBooksStatus('error')
          setBooksError('Could not connect to the server.')
        }
      }
    }

    void loadBooks()
    return () => {
      cancelled = true
    }
  }, [])

  function resetFormState() {
    setEditingBook(null)
    setSelectedColor(COLOR_PRESETS[0])
    setStatus({ type: 'idle', message: '' })
    setFormKey((k) => k + 1)
  }

  function openCreateForm() {
    resetFormState()
    setShowForm(true)
  }

  function closeForm() {
    setShowForm(false)
    resetFormState()
  }

  function startEdit(book: Book) {
    setEditingBook(book)
    setSelectedColor(book.color || COLOR_PRESETS[0])
    setStatus({ type: 'idle', message: '' })
    setShowForm(true)
    setFormKey((k) => k + 1)
  }

  async function handleDownload(bookId: number) {
    setExportError('')
    try {
      const response = await fetch(`/api/books/${bookId}/download`)
      if (!response.ok) {
        const data = (await response.json().catch(() => null)) as { error?: string } | null
        setExportError(data?.error || 'Could not download book.')
        return
      }

      const blob = await response.blob()
      const disposition = response.headers.get('Content-Disposition') || ''
      const match = disposition.match(/filename="?([^";]+)"?/)
      const filename = match?.[1] || 'book-download'

      const url = window.URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      window.URL.revokeObjectURL(url)
    } catch {
      setExportError('Could not connect to the server.')
    }
  }

  async function handleDelete(bookId: number) {
    setExportError('')
    try {
      const response = await fetch(`/api/books/${bookId}`, { method: 'DELETE' })
      const data = (await response.json().catch(() => null)) as { error?: string } | null
      if (!response.ok) {
        setExportError(data?.error || 'Could not delete book.')
        return
      }
      setBooks((prev) => prev.filter((b) => b.id !== bookId))
      if (editingBook?.id === bookId) {
        closeForm()
      }
    } catch {
      setExportError('Could not connect to the server.')
    }
  }

  async function handleExport() {
    setExportError('')
    try {
      const response = await fetch('/api/books/export')
      if (!response.ok) {
        const data = (await response.json().catch(() => null)) as { error?: string } | null
        setExportError(data?.error || 'Could not export books.')
        return
      }

      const blob = await response.blob()
      const disposition = response.headers.get('Content-Disposition') || ''
      const match = disposition.match(/filename="?([^";]+)"?/)
      const filename = match?.[1] || 'okbooks-export.json'

      const url = window.URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      window.URL.revokeObjectURL(url)
    } catch {
      setExportError('Could not connect to the server.')
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = event.currentTarget
    const formData = new FormData(form)
    formData.set('color', selectedColor)

    const isEditing = editingBook !== null
    setStatus({ type: 'loading', message: isEditing ? 'Updating...' : 'Uploading...' })

    try {
      const url = isEditing ? `/api/books/${editingBook.id}` : '/api/books'
      const method = isEditing ? 'PUT' : 'POST'
      const response = await fetch(url, { method, body: formData })

      const data = (await response.json().catch(() => null)) as UploadResponse | null

      if (!response.ok) {
        setStatus({
          type: 'error',
          message: data?.error || (isEditing ? 'Update failed.' : 'Upload failed.'),
        })
        return
      }

      const saved = data?.book
      if (saved && typeof saved.id === 'number') {
        setBooks((prev) => {
          const exists = prev.some((b) => b.id === saved.id)
          if (exists) return prev.map((b) => (b.id === saved.id ? saved : b))
          return [saved, ...prev]
        })
        setBooksStatus('ready')
        setBooksError('')
      }

      setStatus({
        type: 'success',
        message: data?.message || (isEditing ? 'Book updated successfully.' : 'Book uploaded successfully.'),
      })

      if (isEditing) {
        const next = saved ?? editingBook
        setEditingBook(next)
        setSelectedColor(next?.color || COLOR_PRESETS[0])
        setFormKey((k) => k + 1)
      } else {
        form.reset()
        setSelectedColor(COLOR_PRESETS[0])
      }
    } catch {
      setStatus({
        type: 'error',
        message: 'Could not connect to the server.',
      })
    }
  }

  const isEditing = editingBook !== null

  return (
    <main className="app">
      <header className="page-header">
        <h1>okBooks</h1>
      </header>

      <section className="section">
        <div className="section-header">
          <h2>{isEditing ? 'Edit Book' : 'Book Upload'}</h2>
          <button
            type="button"
            onClick={() => {
              if (showForm) closeForm()
              else openCreateForm()
            }}
          >
            {showForm ? 'Close' : 'Upload Book'}
          </button>
        </div>

        {showForm && (
          <form className="upload-form" onSubmit={handleSubmit} key={formKey}>
            <label className="field">
              <span>Name</span>
              <input type="text" name="name" required defaultValue={editingBook?.name ?? ''} />
            </label>

            <label className="field">
              <span>Note</span>
              <textarea name="note" rows={3} defaultValue={editingBook?.note ?? ''} />
            </label>

            <label className="field">
              <span>Year</span>
              <input
                type="number"
                name="year"
                min="0"
                max="9999"
                defaultValue={editingBook?.year ?? ''}
              />
            </label>

            <label className="field">
              <span>Genre</span>
              <input type="text" name="genre" required defaultValue={editingBook?.genre ?? ''} />
            </label>

            <div className="field">
              <span>Color</span>
              <div className="color-presets">
                {COLOR_PRESETS.map((color) => (
                  <button
                    key={color}
                    type="button"
                    className={`color-swatch${selectedColor === color ? ' selected' : ''}`}
                    style={{ backgroundColor: color }}
                    aria-label={`Select color ${color}`}
                    aria-pressed={selectedColor === color}
                    onClick={() => setSelectedColor(color)}
                  />
                ))}
              </div>
            </div>

            <label className="field">
              <span>ISBN</span>
              <input type="text" name="isbn" required defaultValue={editingBook?.isbn ?? ''} />
            </label>

            <label className="field">
              <span>File{isEditing ? ' (optional)' : ''}</span>
              <input type="file" name="file" required={!isEditing} />
            </label>

            <label className="field">
              <span>Pages</span>
              <input
                type="number"
                name="pages"
                min="1"
                required
                defaultValue={editingBook?.pages ?? ''}
              />
            </label>

            <div className="form-actions">
              <button type="submit" disabled={status.type === 'loading'}>
                {status.type === 'loading'
                  ? (isEditing ? 'Updating...' : 'Uploading...')
                  : (isEditing ? 'Update' : 'Save')}
              </button>
              {isEditing && (
                <button type="button" onClick={closeForm}>
                  Cancel
                </button>
              )}
            </div>

            {status.message && (
              <p className="status-message" role="status">
                {status.message}
              </p>
            )}
          </form>
        )}
      </section>

      <section className="section">
        <div className="section-header">
          <h2>Books</h2>
          <button type="button" onClick={handleExport}>Export</button>
        </div>

        {exportError && (
          <p className="list-message" role="alert">
            {exportError}
          </p>
        )}

        {booksStatus === 'loading' && <p className="list-message">Loading books...</p>}

        {booksStatus === 'error' && (
          <p className="list-message" role="alert">
            {booksError || 'Could not load books.'}
          </p>
        )}

        {booksStatus === 'ready' && books.length === 0 && (
          <p className="list-message">No books yet.</p>
        )}

        {booksStatus === 'ready' && books.length > 0 && (
          <ul className="book-list">
            {books.map((book) => (
              <li key={book.id} className="book-item">
                <span className="book-name">
                  {book.name} ({book.isbn})
                </span>
                <div className="book-actions">
                  <button type="button">View</button>
                  <button type="button" onClick={() => startEdit(book)}>Edit</button>
                  <button type="button" onClick={() => handleDownload(book.id)}>Download</button>
                  <button type="button" onClick={() => handleDelete(book.id)}>Delete</button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>
    </main>
  )
}

export default App
