// Package config resolves configuration and credentials from XDG paths,
// environment variables and a 0600 credentials file.
//
// Precedence for a Zernio API key, highest first:
//  1. the --api-key flag
//  2. the profile's api_key_env variable
//  3. ZERNIO_API_KEY
//  4. credentials.toml (mode 0600 only)
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

const (
	// AppName is the directory name under XDG roots.
	AppName = "smc"
	// DefaultBaseURL is Zernio API v2.
	DefaultBaseURL = "https://api.zernio.com/v2"
	// DefaultListen binds the service to loopback.
	DefaultListen = "127.0.0.1:8787"
	// DefaultWorkerURL is the webhook spool origin.
	DefaultWorkerURL = "https://content.mualim.app"
)

// Profile is one Zernio workspace credential.
type Profile struct {
	Label     string `toml:"label,omitempty"`
	BaseURL   string `toml:"base_url,omitempty"`
	APIKeyEnv string `toml:"api_key_env,omitempty"`
}

// Server configures smc-serve.
type Server struct {
	Listen      string `toml:"listen,omitempty"`
	PasswordEnv string `toml:"password_env,omitempty"`
}

// File is the on-disk config.toml.
type File struct {
	DefaultProfile string             `toml:"default_profile,omitempty"`
	DraftsDir      string             `toml:"drafts_dir,omitempty"`
	WorkerURL      string             `toml:"worker_url,omitempty"`
	Profiles       map[string]Profile `toml:"profiles,omitempty"`
	// Groups are named sets of workspace profiles that act as one logical
	// account (all six platforms behind a single name).
	Groups map[string][]string `toml:"groups,omitempty"`
	Server Server              `toml:"server,omitempty"`
}

// ConfigDir returns $XDG_CONFIG_HOME/smc (override: SMC_CONFIG_HOME).
func ConfigDir() string {
	if v := os.Getenv("SMC_CONFIG_HOME"); v != "" {
		return v
	}
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, AppName)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", AppName)
}

// DataDir returns $XDG_DATA_HOME/smc (override: SMC_DATA_HOME).
func DataDir() string {
	if v := os.Getenv("SMC_DATA_HOME"); v != "" {
		return v
	}
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return filepath.Join(v, AppName)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", AppName)
}

// CacheDir returns $XDG_CACHE_HOME/smc (override: SMC_CACHE_HOME).
func CacheDir() string {
	if v := os.Getenv("SMC_CACHE_HOME"); v != "" {
		return v
	}
	if v := os.Getenv("XDG_CACHE_HOME"); v != "" {
		return filepath.Join(v, AppName)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", AppName)
}

// ConfigPath is the config file location.
func ConfigPath() string { return filepath.Join(ConfigDir(), "config.toml") }

// CredentialsPath is the credentials file location.
func CredentialsPath() string { return filepath.Join(ConfigDir(), "credentials.toml") }

// Load reads config.toml, applying defaults. A missing file is not an error.
func Load() (*File, error) {
	f := &File{}
	data, err := os.ReadFile(ConfigPath())
	switch {
	case err == nil:
		if err := toml.Unmarshal(data, f); err != nil {
			return nil, fmt.Errorf("config %s: %w", ConfigPath(), err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	f.applyDefaults()
	return f, nil
}

func (f *File) applyDefaults() {
	if f.DefaultProfile == "" {
		f.DefaultProfile = "default"
	}
	if f.DraftsDir == "" {
		f.DraftsDir = "drafts"
	}
	if f.Server.Listen == "" {
		f.Server.Listen = DefaultListen
	}
	if f.WorkerURL == "" {
		f.WorkerURL = DefaultWorkerURL
	}
	if f.Profiles == nil {
		f.Profiles = map[string]Profile{}
	}
}

// Save writes config.toml back (0644: it holds no secrets).
func (f *File) Save() error {
	f.applyDefaults()
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		return err
	}
	data, err := toml.Marshal(f)
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigPath(), data, 0o644)
}

// ResolveProfile returns the profile name and settings, filling the base URL.
func (f *File) ResolveProfile(name string) (string, Profile) {
	if name == "" {
		name = f.DefaultProfile
	}
	p := f.Profiles[name]
	if p.BaseURL == "" {
		p.BaseURL = DefaultBaseURL
	}
	return name, p
}

// ProfileNames lists configured profiles sorted for stable output.
func (f *File) ProfileNames() []string {
	names := make([]string, 0, len(f.Profiles))
	for name := range f.Profiles {
		names = append(names, name)
	}
	sortStrings(names)
	return names
}
