package books

import (
	"context"
	"log/slog"
	"os"
	"time"
)

// StartCleanup runs the deleted-books cleanup once immediately (in background)
// and then once every 24 hours. It stops when ctx is canceled.
func StartCleanup(ctx context.Context, repo *Repository, trashDir string, retentionDays int) {
	run := func() {
		if err := CleanupDeletedBooks(ctx, repo, trashDir, time.Now().UTC(), retentionDays); err != nil {
			slog.Error("cleanup deleted books failed", "op", "CLEANUP", "status", "FAILED", "reason", err.Error())
		}
	}

	go func() {
		run()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}

// CleanupDeletedBooks permanently removes books that have been in trash for at
// least the configured retention period. It is safe to run repeatedly.
func CleanupDeletedBooks(ctx context.Context, repo *Repository, trashDir string, now time.Time, retentionDays int) error {
	cutoff := now.Add(-time.Duration(retentionDays) * 24 * time.Hour).Format(time.RFC3339)
	items, err := repo.ListDeletedExpired(ctx, cutoff)
	if err != nil {
		return err
	}

	for _, b := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := cleanupOneDeletedBook(ctx, repo, trashDir, b); err != nil {
			slog.Error("permanent deletion failed", "op", "DELETE", "book", b.Name, "isbn", b.ISBN, "status", "FAILED", "reason", err.Error())
			// Keep DB record and retry on next run.
			continue
		}
	}
	return nil
}

func cleanupOneDeletedBook(ctx context.Context, repo *Repository, trashDir string, b Book) error {
	if b.FilePath == "" {
		// No known file location; remove stale DB record.
		slog.Warn("permanent deletion missing file path", "op", "DELETE", "book", b.Name, "isbn", b.ISBN, "status", "WARNING", "reason", "missing file path; removing database record only")
		if err := repo.HardDelete(ctx, b.ID); err != nil {
			return err
		}
		slog.Info("permanent deletion completed", "op", "DELETE", "book", b.Name, "isbn", b.ISBN, "status", "SUCCESS")
		return nil
	}

	path, err := ResolvePathWithin(trashDir, b.FilePath)
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		slog.Warn("trashed file already missing during permanent deletion", "op", "DELETE", "book", b.Name, "isbn", b.ISBN, "status", "WARNING", "reason", "trashed file already missing")
	}
	// File deleted (or already missing) - safe to remove DB record.
	if err := repo.HardDelete(ctx, b.ID); err != nil {
		return err
	}
	slog.Info("permanent deletion completed", "op", "DELETE", "book", b.Name, "isbn", b.ISBN, "status", "SUCCESS")
	return nil
}
