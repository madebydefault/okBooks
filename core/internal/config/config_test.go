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

[database]
path = ""

[database.pool]
conn_max_lifetime = ""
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
	wantDB := filepath.Join(dir, "db", "okbook.db")
	if cfg.Database.Path != wantDB {
		t.Fatalf("database path = %q, want %q", cfg.Database.Path, wantDB)
	}
	if cfg.Database.Pool.MaxOpenConnsValue() != DefaultDBMaxOpenConns {
		t.Fatalf("max_open_conns = %d, want %d", cfg.Database.Pool.MaxOpenConnsValue(), DefaultDBMaxOpenConns)
	}
	if cfg.Database.Pool.MaxIdleConnsValue() != DefaultDBMaxIdleConns {
		t.Fatalf("max_idle_conns = %d, want %d", cfg.Database.Pool.MaxIdleConnsValue(), DefaultDBMaxIdleConns)
	}
	if cfg.Database.Pool.ConnMaxLifetime != DefaultDBConnMaxLifetime {
		t.Fatalf("conn_max_lifetime = %q, want %q", cfg.Database.Pool.ConnMaxLifetime, DefaultDBConnMaxLifetime)
	}
	if cfg.Database.Pool.ConnMaxLifetimeDuration != 0 {
		t.Fatalf("conn_max_lifetime duration = %v, want 0", cfg.Database.Pool.ConnMaxLifetimeDuration)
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

func TestLoad_BackwardCompatWithoutDatabasePool(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[server]
address = ":8080"

[storage]
dir = "storage"

[data]
dir = "data"

[database]
path = "db/okbook.db"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Database.Pool.MaxOpenConnsValue() != 1 || cfg.Database.Pool.MaxIdleConnsValue() != 1 {
		t.Fatalf("pool defaults = %d/%d, want 1/1", cfg.Database.Pool.MaxOpenConnsValue(), cfg.Database.Pool.MaxIdleConnsValue())
	}
	if cfg.Database.Pool.ConnMaxLifetime != "0s" || cfg.Database.Pool.ConnMaxLifetimeDuration != 0 {
		t.Fatalf("conn_max_lifetime = %q/%v, want 0s/0s", cfg.Database.Pool.ConnMaxLifetime, cfg.Database.Pool.ConnMaxLifetimeDuration)
	}
}

func TestLoad_CustomDatabasePool(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[database]
path = "db/okbook.db"

[database.pool]
max_open_conns = 4
max_idle_conns = 2
conn_max_lifetime = "30s"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Database.Pool.MaxOpenConnsValue() != 4 {
		t.Fatalf("max_open_conns = %d", cfg.Database.Pool.MaxOpenConnsValue())
	}
	if cfg.Database.Pool.MaxIdleConnsValue() != 2 {
		t.Fatalf("max_idle_conns = %d", cfg.Database.Pool.MaxIdleConnsValue())
	}
	if cfg.Database.Pool.ConnMaxLifetime != "30s" {
		t.Fatalf("conn_max_lifetime = %q", cfg.Database.Pool.ConnMaxLifetime)
	}
	if cfg.Database.Pool.ConnMaxLifetimeDuration.String() != "30s" {
		t.Fatalf("conn_max_lifetime duration = %v", cfg.Database.Pool.ConnMaxLifetimeDuration)
	}
}

func TestLoad_InvalidDatabasePool(t *testing.T) {
	tests := []struct {
		name string
		pool string
	}{
		{name: "negative max_open_conns", pool: "max_open_conns = -1\nmax_idle_conns = 1\nconn_max_lifetime = \"0s\""},
		{name: "negative max_idle_conns", pool: "max_open_conns = 1\nmax_idle_conns = -1\nconn_max_lifetime = \"0s\""},
		{name: "idle exceeds open", pool: "max_open_conns = 1\nmax_idle_conns = 2\nconn_max_lifetime = \"0s\""},
		{name: "invalid duration", pool: "max_open_conns = 1\nmax_idle_conns = 1\nconn_max_lifetime = \"nope\""},
		{name: "negative duration", pool: "max_open_conns = 1\nmax_idle_conns = 1\nconn_max_lifetime = \"-5s\""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			cfgPath := filepath.Join(dir, "config.toml")
			content := "[database]\npath = \"db/okbook.db\"\n\n[database.pool]\n" + tt.pool + "\n"
			if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Load(cfgPath)
			if err == nil {
				t.Fatalf("expected error for %s", tt.name)
			}
		})
	}
}

func TestLoad_DatabasePathResolution(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[database]
path = "mydb/okbook.db"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	want := filepath.Join(dir, "mydb", "okbook.db")
	if cfg.Database.Path != want {
		t.Fatalf("db path = %q, want %q", cfg.Database.Path, want)
	}

	abs := filepath.Join(dir, "abs.db")
	cfgPath2 := filepath.Join(dir, "config2.toml")
	content2 := "[database]\npath = \"" + abs + "\"\n"
	if err := os.WriteFile(cfgPath2, []byte(content2), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg2, err := Load(cfgPath2)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg2.Database.Path != abs {
		t.Fatalf("abs db path = %q, want %q", cfg2.Database.Path, abs)
	}
}

func TestLoad_DatabasePoolUnlimitedOpenConns(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	content := `
[database]
path = "db/okbook.db"

[database.pool]
max_open_conns = 0
max_idle_conns = 5
conn_max_lifetime = "1m"
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Database.Pool.MaxOpenConnsValue() != 0 {
		t.Fatalf("max_open_conns = %d, want 0", cfg.Database.Pool.MaxOpenConnsValue())
	}
	if cfg.Database.Pool.MaxIdleConnsValue() != 5 {
		t.Fatalf("max_idle_conns = %d, want 5", cfg.Database.Pool.MaxIdleConnsValue())
	}
}
