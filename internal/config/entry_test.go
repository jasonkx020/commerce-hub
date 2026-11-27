package config

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestResolvePanelPathFromSecret(t *testing.T) {
	dir := t.TempDir()
	a, err := ResolvePanelPath(dir, "a-long-entry-secret")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ResolvePanelPath(dir, "a-long-entry-secret")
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
	c, err := ResolvePanelPath(dir, "another-long-entry-secret")
	if err != nil {
		t.Fatal(err)
	}
	if c == a {
		t.Fatal("different secrets produced the same path")
	}
}

func TestResolvePanelPathPersists(t *testing.T) {
	dir := t.TempDir()
	a, err := ResolvePanelPath(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel.secret")); err != nil {
		t.Fatal(err)
	}
	b, err := ResolvePanelPath(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("persisted path changed: %s %s", a, b)
	}
}

func TestResolvePanelPathRejectsShortSecret(t *testing.T) {
	if _, err := ResolvePanelPath(t.TempDir(), "admin"); err == nil {
		t.Fatal("expected short secret to be rejected")
	}
	if _, err := ResolvePanelPath(t.TempDir(), "请换成一段至少16位的密钥"); err == nil {
		t.Fatal("expected sample secret to be rejected")
	}
}

func stringsContainsAdmin(s string) bool {
	return len(s) >= 5 && containsFold(s, "admin")
}

func containsFold(s, sub string) bool {
	return len(s) >= len(sub) && regexp.MustCompile(`(?i)`+sub).MatchString(s)
}
