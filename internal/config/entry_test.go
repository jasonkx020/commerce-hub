package config

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestResolvePanelPathFromSecret(t *testing.T) {
	t.Setenv("COMMERCE_ADMIN_ENTRY", "a-long-entry-secret")
	dir := t.TempDir()
	a, err := ResolvePanelPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ResolvePanelPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("path changed: %s %s", a, b)
	}
	if !regexp.MustCompile(`^/[0-9a-f]{32}$`).MatchString(a) {
		t.Fatalf("path %s", a)
	}
	if stringsContainsAdmin(a) {
		t.Fatalf("path still contains admin: %s", a)
	}
	t.Setenv("COMMERCE_ADMIN_ENTRY", "another-long-entry-secret")
	c, err := ResolvePanelPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c == a {
		t.Fatal("different secrets produced the same path")
	}
}

func TestResolvePanelPathPersists(t *testing.T) {
	t.Setenv("COMMERCE_ADMIN_ENTRY", "")
	dir := t.TempDir()
	a, err := ResolvePanelPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel.secret")); err != nil {
		t.Fatal(err)
	}
	b, err := ResolvePanelPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("persisted path changed: %s %s", a, b)
	}
}

func TestResolvePanelPathRejectsShortSecret(t *testing.T) {
	t.Setenv("COMMERCE_ADMIN_ENTRY", "admin")
	if _, err := ResolvePanelPath(t.TempDir()); err == nil {
		t.Fatal("expected short secret to be rejected")
	}
	t.Setenv("COMMERCE_ADMIN_ENTRY", "请换成一段至少16位的密钥")
	if _, err := ResolvePanelPath(t.TempDir()); err == nil {
		t.Fatal("expected sample secret to be rejected")
	}
}

func stringsContainsAdmin(s string) bool {
	return len(s) >= 5 && (containsFold(s, "admin"))
}

func containsFold(s, sub string) bool {
	return len(s) >= len(sub) && regexp.MustCompile(`(?i)`+sub).MatchString(s)
}
