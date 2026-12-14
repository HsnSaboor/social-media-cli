package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Credential is one profile's stored API key.
type Credential struct {
	APIKey string `toml:"api_key"`
}

// ServerCredential is the smc-serve shared password.
type ServerCredential struct {
	Password string `toml:"password,omitempty"`
}

// Credentials is the on-disk credentials.toml. It is always 0600.
type Credentials struct {
	Profiles map[string]Credential `toml:"profiles,omitempty"`
	Server   ServerCredential      `toml:"server,omitempty"`
}

// LoadCredentials reads credentials.toml. A missing file yields an empty set.
func LoadCredentials() (*Credentials, error) {
	c := &Credentials{Profiles: map[string]Credential{}}
	path := CredentialsPath()
	info, err := os.Stat(path)
	switch {
	case err == nil:
		if info.Mode().Perm()&0o077 != 0 {
			return nil, fmt.Errorf("credentials %s: mode %04o is too open, run: chmod 600 %s", path, info.Mode().Perm(), path)
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("credentials %s: %w", path, err)
	}
	if c.Profiles == nil {
		c.Profiles = map[string]Credential{}
	}
	return c, nil
}

// SaveCredentials writes credentials.toml atomically with mode 0600.
func SaveCredentials(c *Credentials) error {
	if err := os.MkdirAll(ConfigDir(), 0o700); err != nil {
		return err
	}
	data, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	path := CredentialsPath()
	tmp, err := os.CreateTemp(filepath.Dir(path), ".credentials-*.toml")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// SaveAPIKey stores one profile's key, keeping the rest of the file intact.
func SaveAPIKey(profile, key string) error {
	c, err := LoadCredentials()
	if err != nil {
		return err
	}
	c.Profiles[profile] = Credential{APIKey: key}
	return SaveCredentials(c)
}

// APIKey resolves the key for a profile using the documented precedence.
func (f *File) APIKey(profileName, flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	_, p := f.ResolveProfile(profileName)
	if p.APIKeyEnv != "" {
		if v := os.Getenv(p.APIKeyEnv); v != "" {
			return v, nil
		}
	}
	if v := os.Getenv("ZERNIO_API_KEY"); v != "" {
		return v, nil
	}
	c, err := LoadCredentials()
	if err != nil {
		return "", err
	}
	if cred, ok := c.Profiles[profileName]; ok && cred.APIKey != "" {
		return cred.APIKey, nil
	}
	return "", fmt.Errorf("no API key for profile %q: set %s, ZERNIO_API_KEY, or run: smc workspace add %s --api-key-stdin", profileName, envName(p), profileName)
}

func envName(p Profile) string {
	if p.APIKeyEnv != "" {
		return p.APIKeyEnv
	}
	return "ZERNIO_API_KEY"
}

// ServerPassword resolves smc-serve's password: SMC_PASSWORD, then the
// credentials file.
func ServerPassword(passwordEnv string) (string, error) {
	name := passwordEnv
	if name == "" {
		name = "SMC_PASSWORD"
	}
	if v := os.Getenv(name); v != "" {
		return v, nil
	}
	c, err := LoadCredentials()
	if err != nil {
		return "", err
	}
	if c.Server.Password != "" {
		return c.Server.Password, nil
	}
	return "", fmt.Errorf("no service password: set %s or add [server] password to %s", name, CredentialsPath())
}

// Mask hides a secret while keeping enough to recognise it.
func Mask(secret string) string {
	if len(secret) <= 8 {
		return strings.Repeat("*", len(secret))
	}
	return secret[:4] + strings.Repeat("*", len(secret)-8) + secret[len(secret)-4:]
}

func sortStrings(s []string) { sort.Strings(s) }
