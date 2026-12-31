package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

const (
	DefaultAddress = ":8080"
	DefaultDBPath  = "db/okbook.db"

	DefaultDBMaxOpenConns    = 1
	DefaultDBMaxIdleConns    = 1
	DefaultDBConnMaxLifetime = "0s"

	DefaultDeletionRetentionDays = 30
)

type Config struct {
	Server   ServerConfig   `toml:"server"`
	Storage  StorageConfig  `toml:"storage"`
	Database DatabaseConfig `toml:"database"`
	Deletion DeletionConfig `toml:"deletion"`
}

type ServerConfig struct {
	Address string `toml:"address"`
}

type StorageConfig struct {
	Dir string `toml:"dir"`
}

type DatabaseConfig struct {
	Path string             `toml:"path"`
	Pool DatabasePoolConfig `toml:"pool"`
}

type DatabasePoolConfig struct {
	MaxOpenConns    *int   `toml:"max_open_conns"`
	MaxIdleConns    *int   `toml:"max_idle_conns"`
	ConnMaxLifetime string `toml:"conn_max_lifetime"`

	// ConnMaxLifetimeDuration is the parsed value of ConnMaxLifetime.
	// It is populated during config load/validation.
	ConnMaxLifetimeDuration time.Duration `toml:"-"`
}

type DeletionConfig struct {
	RetentionDays *int `toml:"retention_days"`
}

// RetentionDaysValue returns the configured value or the default when unset.
func (d DeletionConfig) RetentionDaysValue() int {
	if d.RetentionDays == nil {
		return DefaultDeletionRetentionDays
	}
	return *d.RetentionDays
}

// MaxOpenConnsValue returns the configured value or the default when unset.
func (p DatabasePoolConfig) MaxOpenConnsValue() int {
	if p.MaxOpenConns == nil {
		return DefaultDBMaxOpenConns
	}
	return *p.MaxOpenConns
}

// MaxIdleConnsValue returns the configured value or the default when unset.
func (p DatabasePoolConfig) MaxIdleConnsValue() int {
	if p.MaxIdleConns == nil {
		return DefaultDBMaxIdleConns
	}
	return *p.MaxIdleConns
}

// ConnMaxLifetimeValue returns the configured duration or the default when unset/invalid.
func (p DatabasePoolConfig) ConnMaxLifetimeValue() time.Duration {
	s := strings.TrimSpace(p.ConnMaxLifetime)
	if s == "" {
		s = DefaultDBConnMaxLifetime
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		d, _ = time.ParseDuration(DefaultDBConnMaxLifetime)
	}
	return d
}

// Default returns a Config with safe defaults.
func Default() Config {
	maxOpen := DefaultDBMaxOpenConns
	maxIdle := DefaultDBMaxIdleConns
	retentionDays := DefaultDeletionRetentionDays
	return Config{
		Server: ServerConfig{
			Address: DefaultAddress,
		},
		Storage: StorageConfig{
			Dir: "storage",
		},
		Database: DatabaseConfig{
			Path: DefaultDBPath,
			Pool: DatabasePoolConfig{
				MaxOpenConns:            &maxOpen,
				MaxIdleConns:            &maxIdle,
				ConnMaxLifetime:         DefaultDBConnMaxLifetime,
				ConnMaxLifetimeDuration: 0,
			},
		},
		Deletion: DeletionConfig{
			RetentionDays: &retentionDays,
		},
	}
}

// Load reads configuration from a TOML file at path.
// Empty string values fall back to defaults. Relative storage.dir and
// database.path are resolved against the config file's directory.
func Load(path string) (Config, error) {
	resolved, err := ResolvePath(path)
	if err != nil {
		return Config{}, err
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", resolved, err)
	}

	cfg := Default()
	meta, err := toml.Decode(string(data), &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", resolved, err)
	}
	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, 0, len(undecoded))
		for _, k := range undecoded {
			keys = append(keys, k.String())
		}
		return Config{}, fmt.Errorf("parse config %q: unknown keys: %s", resolved, strings.Join(keys, ", "))
	}

	cfg.applyDefaults()
	if err := cfg.normalizeAndValidate(filepath.Dir(resolved)); err != nil {
		return Config{}, fmt.Errorf("invalid config %q: %w", resolved, err)
	}

	return cfg, nil
}

func (c *Config) applyDefaults() {
	if strings.TrimSpace(c.Server.Address) == "" {
		c.Server.Address = DefaultAddress
	}
	if strings.TrimSpace(c.Storage.Dir) == "" {
		c.Storage.Dir = "storage"
	}
	if strings.TrimSpace(c.Database.Path) == "" {
		c.Database.Path = DefaultDBPath
	}
	if c.Database.Pool.MaxOpenConns == nil {
		v := DefaultDBMaxOpenConns
		c.Database.Pool.MaxOpenConns = &v
	}
	if c.Database.Pool.MaxIdleConns == nil {
		v := DefaultDBMaxIdleConns
		c.Database.Pool.MaxIdleConns = &v
	}
	if strings.TrimSpace(c.Database.Pool.ConnMaxLifetime) == "" {
		c.Database.Pool.ConnMaxLifetime = DefaultDBConnMaxLifetime
	}
	if c.Deletion.RetentionDays == nil {
		v := DefaultDeletionRetentionDays
		c.Deletion.RetentionDays = &v
	}
}

func (c *Config) normalizeAndValidate(configDir string) error {
	c.Server.Address = strings.TrimSpace(c.Server.Address)
	c.Storage.Dir = strings.TrimSpace(c.Storage.Dir)
	c.Database.Path = strings.TrimSpace(c.Database.Path)
	c.Database.Pool.ConnMaxLifetime = strings.TrimSpace(c.Database.Pool.ConnMaxLifetime)

	if c.Server.Address == "" {
		return errors.New("server.address must not be empty")
	}
	if strings.ContainsAny(c.Server.Address, " \t\n\r") {
		return errors.New("server.address must not contain whitespace")
	}
	if c.Storage.Dir == "" {
		return errors.New("storage.dir must not be empty")
	}
	if c.Database.Path == "" {
		return errors.New("database.path must not be empty")
	}

	if !filepath.IsAbs(c.Storage.Dir) {
		c.Storage.Dir = filepath.Clean(filepath.Join(configDir, c.Storage.Dir))
	} else {
		c.Storage.Dir = filepath.Clean(c.Storage.Dir)
	}
	if !filepath.IsAbs(c.Database.Path) {
		c.Database.Path = filepath.Clean(filepath.Join(configDir, c.Database.Path))
	} else {
		c.Database.Path = filepath.Clean(c.Database.Path)
	}

	maxOpen := *c.Database.Pool.MaxOpenConns
	maxIdle := *c.Database.Pool.MaxIdleConns
	if maxOpen < 0 {
		return errors.New("database.pool.max_open_conns must be >= 0")
	}
	if maxIdle < 0 {
		return errors.New("database.pool.max_idle_conns must be >= 0")
	}
	if maxOpen > 0 && maxIdle > maxOpen {
		return fmt.Errorf("database.pool.max_idle_conns (%d) must not exceed max_open_conns (%d)", maxIdle, maxOpen)
	}

	d, err := time.ParseDuration(c.Database.Pool.ConnMaxLifetime)
	if err != nil {
		return fmt.Errorf("database.pool.conn_max_lifetime: %w", err)
	}
	if d < 0 {
		return errors.New("database.pool.conn_max_lifetime must be >= 0")
	}
	c.Database.Pool.ConnMaxLifetimeDuration = d

	retentionDays := c.Deletion.RetentionDaysValue()
	if retentionDays <= 0 {
		return errors.New("deletion.retention_days must be greater than 0")
	}

	return nil
}

// ResolvePath returns an existing config file path. If path is absolute it is
// returned as-is. Otherwise it checks CWD, then walks up parent directories
// (so the repo-root config.toml is found when running from subdirectories like
// server/), then falls back to walking up from the executable's directory.
func ResolvePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("config path is empty")
	}
	if filepath.IsAbs(path) {
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("config file %q: %w", path, err)
		}
		return filepath.Clean(path), nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve config path: %w", err)
	}

	if resolved, ok := findUpward(cwd, path); ok {
		return resolved, nil
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, ok := findUpward(filepath.Dir(exe), path); ok {
			return resolved, nil
		}
	}

	return "", fmt.Errorf("config file %q not found (searched upward from %q; use -config to set an explicit path)", path, cwd)
}

func findUpward(startDir, name string) (string, bool) {
	dir := startDir
	for {
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() {
			return candidate, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
