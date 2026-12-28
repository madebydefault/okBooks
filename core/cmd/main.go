package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"

	"server/internal/appinit"
	"server/internal/config"
	"server/internal/database"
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

	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", hello)

	log.Printf("config loaded (storage dir: %s, data dir: %s, db: %s)", cfg.Storage.Dir, cfg.Data.Dir, cfg.Database.Path)
	log.Printf("listening on http://%s", cfg.Server.Address)
	log.Fatal(http.ListenAndServe(cfg.Server.Address, mux))
}
