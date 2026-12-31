package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
)

const (
	colorReset  = "\x1b[0m"
	colorDim    = "\x1b[2m"
	colorRed    = "\x1b[31m"
	colorGreen  = "\x1b[32m"
	colorYellow = "\x1b[33m"
	colorCyan   = "\x1b[36m"
)

type Handler struct {
	w     io.Writer
	color bool
	mu    sync.Mutex
}

func NewHandler(w io.Writer) *Handler {
	return &Handler{w: w, color: colorEnabled(w)}
}

func colorEnabled(w io.Writer) bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func (h *Handler) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (h *Handler) Handle(_ context.Context, r slog.Record) error {
	ts := r.Time.UTC().Format("2006-01-02 15:04:05 UTC")
	level := strings.ToUpper(r.Level.String())
	// Normalize WARN naming.
	if r.Level == slog.LevelWarn {
		level = "WARN"
	}

	attrs := map[string]string{}
	var extras []string
	r.Attrs(func(a slog.Attr) bool {
		key := a.Key
		val := fmt.Sprint(a.Value.Any())
		switch key {
		case "op", "book", "isbn", "status", "reason", "changed":
			attrs[key] = val
		default:
			extras = append(extras, key+"="+val)
		}
		return true
	})

	op := strings.ToUpper(attrs["op"])
	status := strings.ToUpper(attrs["status"])
	book := attrs["book"]
	isbn := attrs["isbn"]
	reason := attrs["reason"]
	changed := attrs["changed"]

	levelColor := h.levelColor(r.Level, status)
	statusColor := h.statusColor(status)

	var b strings.Builder
	// Timestamp (dim/neutral)
	b.WriteString(h.dim("["))
	b.WriteString(h.dim(ts))
	b.WriteString(h.dim("] "))
	// Level (colored)
	b.WriteString("[")
	b.WriteString(h.wrap(levelColor, level))
	b.WriteString("] ")
	// Operation
	if op != "" {
		b.WriteString("[")
		b.WriteString(op)
		b.WriteString("]")
		// pad for readability (UPLOAD/DOWNLOAD/EDIT/DELETE)
		for i := len(op); i < 8; i++ {
			b.WriteByte(' ')
		}
		b.WriteByte(' ')
	}

	if book != "" {
		b.WriteString("Book: ")
		b.WriteString(fmt.Sprintf("%q", book))
	}
	if isbn != "" {
		if book != "" {
			b.WriteString(" | ")
		}
		b.WriteString("ISBN: ")
		b.WriteString(isbn)
	}
	if changed != "" {
		b.WriteString(" | Changed: ")
		b.WriteString(changed)
	}
	if status != "" {
		b.WriteString(" | Status: ")
		b.WriteString(h.wrap(statusColor, status))
	}
	if reason != "" {
		b.WriteString(" | Reason: ")
		b.WriteString(reason)
	}
	// If no structured book attrs, fall back to message.
	if op == "" && book == "" && isbn == "" && status == "" {
		b.WriteString(r.Message)
	} else if r.Message != "" && op == "" {
		b.WriteString(r.Message)
	}
	for _, e := range extras {
		b.WriteString(" | ")
		b.WriteString(e)
	}
	b.WriteByte('\n')

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.w, b.String())
	return err
}

func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler { return h }
func (h *Handler) WithGroup(name string) slog.Handler       { return h }

func (h *Handler) levelColor(level slog.Level, status string) string {
	switch {
	case level >= slog.LevelError:
		return colorRed
	case level >= slog.LevelWarn:
		return colorYellow
	case status == "SUCCESS":
		return colorGreen
	default:
		return colorCyan
	}
}

func (h *Handler) statusColor(status string) string {
	switch status {
	case "SUCCESS":
		return colorGreen
	case "FAILED":
		return colorRed
	case "WARNING":
		return colorYellow
	default:
		return ""
	}
}

func (h *Handler) dim(s string) string {
	return h.wrap(colorDim, s)
}

func (h *Handler) wrap(color, s string) string {
	if !h.color || color == "" || s == "" {
		return s
	}
	return color + s + colorReset
}
