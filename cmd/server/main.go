package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/memo-rs/commerce-hub/internal/api"
	"github.com/memo-rs/commerce-hub/internal/config"
	"github.com/memo-rs/commerce-hub/internal/db"
	"github.com/memo-rs/commerce-hub/internal/license"
	"github.com/memo-rs/commerce-hub/internal/mail"
)

func main() {
	cfg := config.Load()
	_ = os.MkdirAll(cfg.DataDir, 0o755)
	_ = os.MkdirAll(cfg.KeysDir(), 0o755)
	_ = os.MkdirAll(cfg.ReleasesDir(), 0o755)
	_ = os.MkdirAll(cfg.MailOutDir(), 0o755)

	store, err := db.Open(cfg.DBPath())
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	if err := store.EnsureAdmin(cfg.AdminPass); err != nil {
		log.Fatal(err)
	}
	if err := store.SeedProducts(); err != nil {
		log.Fatal(err)
	}

	keys := license.KeyStore{Dir: cfg.KeysDir()}
	api.LogPubkeys(keys, []string{"memo", "lumen", "ime"})

	mailer := mail.New(cfg)
	log.Printf("mail driver=%s public_base=%s", mailer.Driver(), cfg.PublicBase)

	panelPath, err := config.ResolvePanelPath(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	cfg.PanelPath = panelPath
	entryLine := cfg.PublicBase + panelPath + "\n"
	if err := os.WriteFile(filepath.Join(cfg.DataDir, "panel.path"), []byte(entryLine), 0o600); err != nil {
		log.Fatal(err)
	}
	log.Printf("panel %s%s", cfg.PublicBase, panelPath)

	webDir := envOr("COMMERCE_WEB_DIR", findWebDir())
	srv := api.New(cfg, store, mailer, webDir)
	log.Printf("commerce-hub listening on %s (web=%s)", cfg.Addr, webDir)
	log.Fatal(http.ListenAndServe(cfg.Addr, srv.Handler()))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func findWebDir() string {
	candidates := []string{"web", filepath.Join("..", "..", "web")}
	if exe, err := os.Executable(); err == nil {
		candidates = append([]string{filepath.Join(filepath.Dir(exe), "web")}, candidates...)
	}
	wd, _ := os.Getwd()
	for _, c := range candidates {
		p := c
		if !filepath.IsAbs(p) {
			p = filepath.Join(wd, c)
		}
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return "web"
}
