package config

import (
	"os"
	"path/filepath"
	"testing"
)

func withTempHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("SMC_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("SMC_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("SMC_CACHE_HOME", filepath.Join(dir, "cache"))
}

func TestLoadDefaults(t *testing.T) {
	withTempHome(t)
	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if f.DefaultProfile != "default" || f.DraftsDir != "drafts" || f.Server.Listen != DefaultListen {
		t.Fatalf("unexpected defaults: %+v", f)
	}
	name, p := f.ResolveProfile("")
	if name != "default" || p.BaseURL != DefaultBaseURL {
		t.Fatalf("ResolveProfile = %q %+v", name, p)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	withTempHome(t)
	f, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	f.DefaultProfile = "work"
	f.Profiles["work"] = Profile{Label: "Work", APIKeyEnv: "WORK_KEY"}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.DefaultProfile != "work" || got.Profiles["work"].APIKeyEnv != "WORK_KEY" {
		t.Fatalf("round trip lost data: %+v", got)
	}
}

func TestAPIKeyPrecedence(t *testing.T) {
	withTempHome(t)
	f, _ := Load()
	f.Profiles["work"] = Profile{APIKeyEnv: "WORK_KEY"}
	t.Setenv("WORK_KEY", "env-profile")
	t.Setenv("ZERNIO_API_KEY", "env-global")

	if got, err := f.APIKey("work", "flag-key"); err != nil || got != "flag-key" {
		t.Fatalf("flag precedence: %q %v", got, err)
	}
	if got, _ := f.APIKey("work", ""); got != "env-profile" {
		t.Fatalf("profile env precedence: %q", got)
	}
	t.Setenv("WORK_KEY", "")
	if got, _ := f.APIKey("work", ""); got != "env-global" {
		t.Fatalf("global env precedence: %q", got)
	}
	t.Setenv("ZERNIO_API_KEY", "")
	if err := SaveAPIKey("work", "file-key"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.APIKey("work", ""); got != "file-key" {
		t.Fatalf("file precedence: %q", got)
	}
}

func TestCredentialsPermissions(t *testing.T) {
	withTempHome(t)
	if err := os.MkdirAll(ConfigDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	path := CredentialsPath()
	if err := os.WriteFile(path, []byte("[profiles.x]\napi_key = \"k\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCredentials(); err == nil {
		t.Fatal("expected an error for 0644 credentials")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := LoadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if c.Profiles["x"].APIKey != "k" {
		t.Fatalf("credentials = %+v", c)
	}
}

func TestSaveCredentialsIs0600(t *testing.T) {
	withTempHome(t)
	if err := SaveAPIKey("a", "secret"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(CredentialsPath())
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("mode = %04o, want 0600", perm)
	}
}

func TestMask(t *testing.T) {
	if got := Mask("sk_1234567890"); got != "sk_1*****7890" {
		t.Fatalf("Mask = %q", got)
	}
	if got := Mask("short"); got != "*****" {
		t.Fatalf("Mask(short) = %q", got)
	}
}
