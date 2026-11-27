package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Addr       string
	DataDir    string
	PublicBase string
	WebDir     string
	AdminPass  string
	AdminEntry string
	PanelPath  string // unlisted prefix, "/{32 hex}"
	MailDriver string // auto|smtp|log
	SMTPHost   string
	SMTPPort   int
	SMTPUser   string
	SMTPPass   string
	SMTPFrom   string
}

// Load reads COMMERCE_* environment variables (call LoadDotEnv first if using .env).
func Load() Config {
	cfg := Config{
		Addr:       env("COMMERCE_ADDR", ":8080"),
		DataDir:    env("COMMERCE_DATA_DIR", "./data"),
		PublicBase: strings.TrimRight(env("COMMERCE_PUBLIC_BASE", "http://127.0.0.1:8080"), "/"),
		WebDir:     strings.TrimSpace(os.Getenv("COMMERCE_WEB_DIR")),
		AdminPass:  env("COMMERCE_ADMIN_PASSWORD", "admin"),
		AdminEntry: strings.TrimSpace(os.Getenv("COMMERCE_ADMIN_ENTRY")),
		MailDriver: strings.ToLower(env("COMMERCE_MAIL_DRIVER", "auto")),
		SMTPHost:   os.Getenv("COMMERCE_SMTP_HOST"),
		SMTPPort:   envInt("COMMERCE_SMTP_PORT", 587),
		SMTPUser:   os.Getenv("COMMERCE_SMTP_USER"),
		SMTPPass:   os.Getenv("COMMERCE_SMTP_PASS"),
		SMTPFrom:   env("COMMERCE_SMTP_FROM", "noreply@example.com"),
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "./data"
	}
	if cfg.MailDriver == "" {
		cfg.MailDriver = "auto"
	}
	if cfg.SMTPPort <= 0 {
		cfg.SMTPPort = 587
	}
	return cfg
}

func (c Config) DBPath() string      { return filepath.Join(c.DataDir, "commerce.db") }
func (c Config) KeysDir() string     { return filepath.Join(c.DataDir, "keys") }
func (c Config) ReleasesDir() string { return filepath.Join(c.DataDir, "releases") }
func (c Config) MailOutDir() string  { return filepath.Join(c.DataDir, "mail-out") }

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
