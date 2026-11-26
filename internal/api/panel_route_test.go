package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/memo-rs/commerce-hub/internal/config"
	"github.com/memo-rs/commerce-hub/internal/db"
)

func TestPanelEntryHidden(t *testing.T) {
	t.Setenv("COMMERCE_ADMIN_ENTRY", "a-long-entry-secret")
	dir := t.TempDir()
	panelPath, err := config.ResolvePanelPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(filepath.Join(dir, "commerce.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.EnsureAdmin("s3cret-password"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		DataDir:    dir,
		PublicBase: "http://127.0.0.1:8080",
		PanelPath:  panelPath,
	}
	h := New(cfg, store, nil, filepath.Join("..", "..", "web")).Handler()

	for _, p := range []string{"/admin", "/admin/", "/admin/api/login", "/shared/admin.html", "/shared/admin.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status %d body %q", p, rec.Code, rec.Body.String())
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, panelPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("panel %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "/admin") {
		t.Fatal("page still contains /admin")
	}
	if !strings.Contains(body, `<base href="`+panelPath+`/"`) {
		t.Fatalf("base href missing")
	}
	if rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("missing referrer policy")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, panelPath+"/assets/app.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("script %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "/admin") {
		t.Fatal("script still contains /admin")
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, panelPath+"/api/login", strings.NewReader(`{"password":"s3cret-password"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %d %s", rec.Code, rec.Body.String())
	}
	var sess *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "ch_sess" {
			sess = c
		}
	}
	if sess == nil || sess.Path != panelPath || !sess.HttpOnly {
		t.Fatalf("session cookie = %#v", sess)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/admin/api/login", strings.NewReader(`{"password":"s3cret-password"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("old login status %d", rec.Code)
	}
}
