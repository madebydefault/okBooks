package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_ValidConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[server]
address = "127.0.0.1:9090"

[storage]
dir = "mydata"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Server.Address != "127.0.0.1:9090" {
		t.Fatalf("address = %q", cfg.Server.Address)
	}
	wantDir := filepath.Join(dir, "mydata")
	if cfg.Storage.Dir != wantDir {
		t.Fatalf("storage dir = %q, want %q", cfg.Storage.Dir, wantDir)
	}
}

func TestLoad_EmptyValuesUseDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[server]
address = ""

[storage]
dir = ""

[data]
dir = ""
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Server.Address != DefaultAddress {
		t.Fatalf("address = %q, want %q", cfg.Server.Address, DefaultAddress)
	}
	wantStorage := filepath.Join(dir, "storage")
	if cfg.Storage.Dir != wantStorage {
		t.Fatalf("storage dir = %q, want %q", cfg.Storage.Dir, wantStorage)
	}
	wantData := filepath.Join(dir, "data")
	if cfg.Data.Dir != wantData {
		t.Fatalf("data dir = %q, want %q", cfg.Data.Dir, wantData)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoad_InvalidTOML(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("[server\naddress="), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(cfgPath)
	if err == nil {
		t.Fatal("expected parse error")
	}
}

func TestLoad_UnknownKeys(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[server]
address = ":8080"
unknown = "nope"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(cfgPath)
	if err == nil {
		t.Fatal("expected unknown key error")
	}
}

func TestLoad_RelativePathSearchesUpward(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("[server]\naddress=\":7777\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "server", "cmd")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(nested); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })

	cfg, err := Load("config.toml")
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Server.Address != ":7777" {
		t.Fatalf("address = %q", cfg.Server.Address)
	}
}
