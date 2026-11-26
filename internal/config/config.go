package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Addr         string
	DataDir      string
	PublicBase   string
	AdminPass    string
	PanelPath    string // unlisted prefix, "/{32 hex}"
	MailDriver   string // auto|smtp|log
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPass     string
	SMTPFrom     string
}

func Load() Config {
	dataDir := env("COMMERCE_DATA_DIR", "./data")
	cfg := Config{
		Addr:       env("COMMERCE_ADDR", ":8080"),
		DataDir:    dataDir,
		PublicBase: strings.TrimRight(env("COMMERCE_PUBLIC_BASE", "http://127.0.0.1:8080"), "/"),
		AdminPass:  env("COMMERCE_ADMIN_PASSWORD", "admin"),
		MailDriver: strings.ToLower(env("COMMERCE_MAIL_DRIVER", "auto")),
		SMTPHost:   env("COMMERCE_SMTP_HOST", ""),
		SMTPPort:   envInt("COMMERCE_SMTP_PORT", 587),
		SMTPUser:   env("COMMERCE_SMTP_USER", ""),
		SMTPPass:   env("COMMERCE_SMTP_PASS", ""),
		SMTPFrom:   env("COMMERCE_SMTP_FROM", "noreply@example.com"),
	}
	return cfg
}

func (c Config) DBPath() string       { return filepath.Join(c.DataDir, "commerce.db") }
func (c Config) KeysDir() string      { return filepath.Join(c.DataDir, "keys") }
func (c Config) ReleasesDir() string  { return filepath.Join(c.DataDir, "releases") }
func (c Config) MailOutDir() string   { return filepath.Join(c.DataDir, "mail-out") }

func (c Config) SMTPConfigured() bool {
	return c.SMTPHost != "" && c.SMTPFrom != ""
}

func (c Config) ResolvedMailDriver() string {
	switch c.MailDriver {
	case "smtp", "log":
		return c.MailDriver
	default:
		if c.SMTPConfigured() {
			return "smtp"
		}
		return "log"
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
