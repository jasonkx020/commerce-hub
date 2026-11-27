package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/memo-rs/commerce-hub/internal/api"
	"github.com/memo-rs/commerce-hub/internal/config"
	"github.com/memo-rs/commerce-hub/internal/db"
	"github.com/memo-rs/commerce-hub/internal/license"
	"github.com/memo-rs/commerce-hub/internal/mail"
	"github.com/memo-rs/commerce-hub/web"
)

func main() {
	envPath := flag.String("env", "", "path to .env (default: COMMERCE_ENV_FILE or ./.env)")
	flag.Parse()

	loaded, err := config.LoadDotEnv(*envPath)
	if err != nil {
		log.Fatal(err)
	}
	if loaded != "" {
		log.Printf("env %s", loaded)
	}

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

	panelPath, err := config.ResolvePanelPath(cfg.DataDir, cfg.AdminEntry)
	if err != nil {
		log.Fatal(err)
	}
	cfg.PanelPath = panelPath
	entryLine := cfg.PublicBase + panelPath + "\n"
	if err := os.WriteFile(filepath.Join(cfg.DataDir, "panel.path"), []byte(entryLine), 0o600); err != nil {
		log.Fatal(err)
	}
	log.Printf("panel %s%s", cfg.PublicBase, panelPath)

	webFS, webSrc := resolveWebFS(cfg.WebDir)
	srv := api.New(cfg, store, mailer, webFS)
	log.Printf("commerce-hub listening on %s (web=%s)", cfg.Addr, webSrc)
	log.Fatal(http.ListenAndServe(cfg.Addr, srv.Handler()))
}

func resolveWebFS(dir string) (fs.FS, string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return web.FS, "embedded"
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		log.Fatalf("COMMERCE_WEB_DIR=%q: %v", dir, err)
	}
	return os.DirFS(dir), "dir:" + dir
}
