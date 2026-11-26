package config

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolvePanelPath returns the unlisted panel prefix, "/{32 hex}".
// COMMERCE_ADMIN_ENTRY is the secret, not the public path. When it is unset,
// a random secret is stored in data/panel.secret and reused on later starts.
func ResolvePanelPath(dataDir string) (string, error) {
	secret := strings.TrimSpace(os.Getenv("COMMERCE_ADMIN_ENTRY"))
	if secret == "" {
		var err error
		secret, err = loadOrCreatePanelSecret(dataDir)
		if err != nil {
			return "", err
		}
	} else if len(secret) < 16 || secret == "请换成一段至少16位的密钥" {
		return "", fmt.Errorf("COMMERCE_ADMIN_ENTRY must be at least 16 characters and not the sample value")
	}
	sum := sha256.Sum256([]byte("commerce-entry-v1\n" + secret))
	return "/" + hex.EncodeToString(sum[:16]), nil
}

func loadOrCreatePanelSecret(dataDir string) (string, error) {
	path := filepath.Join(dataDir, "panel.secret")
	b, err := os.ReadFile(path)
	if err == nil {
		secret := strings.TrimSpace(string(b))
		if secret == "" {
			return "", fmt.Errorf("panel secret file is empty")
		}
		return secret, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	secret := hex.EncodeToString(buf)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(secret+"\n"), 0o600); err != nil {
		return "", err
	}
	return secret, nil
}
