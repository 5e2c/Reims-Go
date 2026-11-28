package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Nwflower/reims-go/internal/i18n"
)

type Config struct {
	DataRoot      string      `json:"data_root"`
	Locale        i18n.Locale `json:"locale"`
	ActiveRuntime string      `json:"active_runtime,omitempty"`
	AutoPinPCores bool        `json:"auto_pin_pcores"`
	DefaultGPU    string      `json:"default_gpu,omitempty"`
}

func DefaultDataRoot() string {
	if v := os.Getenv("REIMS_GO_DATA_ROOT"); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		if st, err := os.Stat(`D:\`); err == nil && st.IsDir() {
			return `D:\Data\reims-go`
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "reims-go-data"
	}
	return filepath.Join(home, "reims-go-data")
}

func DefaultConfigPath() string {
	return filepath.Join(DefaultDataRoot(), "reims-go.json")
}

func Default() *Config {
	return &Config{
		DataRoot:      DefaultDataRoot(),
		Locale:        i18n.Detect(),
		AutoPinPCores: true,
		DefaultGPU:    "auto",
	}
}

func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultConfigPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return nil, err
	}
	cfg := Default()
	if err := json.Unmarshal(raw, cfg); err != nil {
		return nil, err
	}
	if cfg.DataRoot == "" {
		cfg.DataRoot = DefaultDataRoot()
	}
	cfg.Locale = i18n.Normalize(string(cfg.Locale))
	return cfg, nil
}

func Save(path string, cfg *Config) error {
	if path == "" {
		path = filepath.Join(cfg.DataRoot, "reims-go.json")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func (c *Config) RuntimesDir() string { return filepath.Join(c.DataRoot, "runtimes") }
func (c *Config) XDGConfigDir() string { return filepath.Join(c.DataRoot, "config") }
func (c *Config) XDGDataDir() string   { return filepath.Join(c.DataRoot, "data") }
func (c *Config) XDGCacheDir() string  { return filepath.Join(c.DataRoot, "cache") }
func (c *Config) ImagesDir() string    { return filepath.Join(c.DataRoot, "images") }

func (c *Config) EnsureDirs() error {
	for _, d := range []string{
		c.DataRoot,
		c.RuntimesDir(),
		c.XDGConfigDir(),
		c.XDGDataDir(),
		c.XDGCacheDir(),
		c.ImagesDir(),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}
