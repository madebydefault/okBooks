package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

const DefaultAddress = ":8080"

type Config struct {
	Server  ServerConfig  `toml:"server"`
	Storage StorageConfig `toml:"storage"`
	Data    DataConfig    `toml:"data"`
}

type ServerConfig struct {
	Address string `toml:"address"`
}

type StorageConfig struct {
	Dir string `toml:"dir"`
}

type DataConfig struct {
	Dir string `toml:"dir"`
}

// Default returns a Config with safe defaults.
func Default() Config {
	return Config{
		Server: ServerConfig{
			Address: DefaultAddress,
		},
		Storage: StorageConfig{
			Dir: "storage",
		},
		Data: DataConfig{
			Dir: "data",
		},
	}
}

// Load reads configuration from a TOML file at path.
// Empty string values fall back to defaults. Relative storage.dir is resolved
// against the config file's directory.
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
	if strings.TrimSpace(c.Data.Dir) == "" {
		c.Data.Dir = "data"
	}
}

func (c *Config) normalizeAndValidate(configDir string) error {
	c.Server.Address = strings.TrimSpace(c.Server.Address)
	c.Storage.Dir = strings.TrimSpace(c.Storage.Dir)
	c.Data.Dir = strings.TrimSpace(c.Data.Dir)

	if c.Server.Address == "" {
		return errors.New("server.address must not be empty")
	}
	if strings.ContainsAny(c.Server.Address, " \t\n\r") {
		return errors.New("server.address must not contain whitespace")
	}
	if c.Storage.Dir == "" {
		return errors.New("storage.dir must not be empty")
	}
	if c.Data.Dir == "" {
		return errors.New("data.dir must not be empty")
	}

	if !filepath.IsAbs(c.Storage.Dir) {
		c.Storage.Dir = filepath.Clean(filepath.Join(configDir, c.Storage.Dir))
	} else {
		c.Storage.Dir = filepath.Clean(c.Storage.Dir)
	}
	if !filepath.IsAbs(c.Data.Dir) {
		c.Data.Dir = filepath.Clean(filepath.Join(configDir, c.Data.Dir))
	} else {
		c.Data.Dir = filepath.Clean(c.Data.Dir)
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
