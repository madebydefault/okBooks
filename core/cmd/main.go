package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"log/slog"
	"net/http"
	"os"

	"server/internal/appinit"
	"server/internal/books"
	"server/internal/config"
	"server/internal/database"
	"server/internal/logging"
)

type Message struct {
	Text string `json:"text"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json response: %v", err)
	}
}

func hello(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, Message{Text: "Hello"})
}

func main() {
	logger := slog.New(logging.NewHandler(os.Stdout))
	slog.SetDefault(logger)

	configPath := flag.String("config", "config.toml", "path to config.toml (absolute or relative; searched upward from CWD)")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	if err := appinit.EnsureRuntimeDirs(cfg); err != nil {
		log.Fatalf("init runtime dirs: %v", err)
	}

	db, err := database.Open(cfg)
	if err != nil {
		log.Fatalf("init database: %v", err)
	}
	defer db.Close()

	bookRepo := books.NewRepository(db)
	bookHandler := books.NewHandler(bookRepo, cfg.Storage.Dir)

	books.StartCleanup(context.Background(), bookRepo, bookHandler.TrashDir, cfg.Deletion.RetentionDaysValue())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", hello)
	mux.HandleFunc("GET /api/books", bookHandler.List)
	mux.HandleFunc("GET /api/books/export", bookHandler.Export)
	mux.HandleFunc("GET /api/books/{id}/download", bookHandler.Download)
	mux.HandleFunc("POST /api/books", bookHandler.Upload)
	mux.HandleFunc("PUT /api/books/{id}", bookHandler.Update)
	mux.HandleFunc("DELETE /api/books/{id}", bookHandler.Delete)

	log.Printf("config loaded (storage dir: %s, db: %s)", cfg.Storage.Dir, cfg.Database.Path)
	log.Printf("listening on http://%s", cfg.Server.Address)
	log.Fatal(http.ListenAndServe(cfg.Server.Address, mux))
}
