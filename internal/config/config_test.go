package config

import (
	"os"
	"path/filepath"
	"testing"
)

func unsetForTest(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		k := k
		v, ok := os.LookupEnv(k)
		t.Cleanup(func() {
			if ok {
				_ = os.Setenv(k, v)
			} else {
				_ = os.Unsetenv(k)
			}
		})
		_ = os.Unsetenv(k)
	}
}

func TestLoadDotEnvSetsMissingOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	body := "COMMERCE_ADDR=:9090\nCOMMERCE_ADMIN_PASSWORD=from-file\n# comment\nexport COMMERCE_PUBLIC_BASE=\"https://shop.example\"\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	unsetForTest(t, "COMMERCE_ENV_FILE", "COMMERCE_ADMIN_PASSWORD", "COMMERCE_PUBLIC_BASE")
	t.Setenv("COMMERCE_ADDR", ":7070") // already set → must not overwrite

	loaded, err := LoadDotEnv(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded != path {
		t.Fatalf("loaded %q", loaded)
	}
	if got := os.Getenv("COMMERCE_ADDR"); got != ":7070" {
		t.Fatalf("ADDR should keep existing env, got %q", got)
	}
	if got := os.Getenv("COMMERCE_ADMIN_PASSWORD"); got != "from-file" {
		t.Fatalf("ADMIN_PASSWORD %q", got)
	}
	if got := os.Getenv("COMMERCE_PUBLIC_BASE"); got != "https://shop.example" {
		t.Fatalf("PUBLIC_BASE %q", got)
	}

	cfg := Load()
	if cfg.Addr != ":7070" {
		t.Fatalf("cfg.Addr %q", cfg.Addr)
	}
	if cfg.AdminPass != "from-file" {
		t.Fatalf("cfg.AdminPass %q", cfg.AdminPass)
	}
	if cfg.PublicBase != "https://shop.example" {
		t.Fatalf("cfg.PublicBase %q", cfg.PublicBase)
	}
}

func TestLoadDotEnvMissingDefaultOK(t *testing.T) {
	unsetForTest(t, "COMMERCE_ENV_FILE")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	loaded, err := LoadDotEnv("")
	if err != nil {
		t.Fatal(err)
	}
	if loaded != "" {
		t.Fatalf("expected empty loaded, got %q", loaded)
	}
}

func TestLoadDotEnvMissingExplicitFails(t *testing.T) {
	_, err := LoadDotEnv(filepath.Join(t.TempDir(), "nope.env"))
	if err == nil {
		t.Fatal("expected missing explicit env file to fail")
	}
}
