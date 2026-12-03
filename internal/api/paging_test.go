package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/memo-rs/commerce-hub/internal/config"
	"github.com/memo-rs/commerce-hub/internal/db"
	"github.com/memo-rs/commerce-hub/internal/models"
)

func TestStatsVisitsPagination(t *testing.T) {
	dir := t.TempDir()
	panelPath, err := config.ResolvePanelPath(dir, "page-entry-secret-xxx")
	if err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(filepath.Join(dir, "commerce.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.EnsureAdmin("pass-word-1234"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := store.CreateSiteVisit(models.SiteVisit{
			Path: "/memo", Product: "memo", IP: fmt.Sprintf("203.0.113.%d", i+1), CreatedAt: models.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Config{DataDir: dir, PublicBase: "http://127.0.0.1:8080", PanelPath: panelPath}
	h := New(cfg, store, nil, nil).Handler()

	login := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, panelPath+"/api/login", strings.NewReader(`{"password":"pass-word-1234"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(login, req)
	if login.Code != 200 {
		t.Fatalf("login %d %s", login.Code, login.Body.String())
	}
	var cookie *http.Cookie
	for _, c := range login.Result().Cookies() {
		if c.Name == "ch_sess" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("no session")
	}

	page1 := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/stats/visits?product=memo&page=1&page_size=2", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(page1, req)
	if page1.Code != 200 {
		t.Fatalf("page1 %d %s", page1.Code, page1.Body.String())
	}
	var p1 map[string]any
	if err := json.Unmarshal(page1.Body.Bytes(), &p1); err != nil {
		t.Fatal(err)
	}
	items1, _ := p1["items"].([]any)
	if len(items1) != 2 || int(p1["total"].(float64)) != 5 || int(p1["page"].(float64)) != 1 {
		t.Fatalf("page1 %#v", p1)
	}

	page3 := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/stats/visits?product=memo&page=3&page_size=2", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(page3, req)
	if page3.Code != 200 {
		t.Fatalf("page3 %d", page3.Code)
	}
	var p3 map[string]any
	if err := json.Unmarshal(page3.Body.Bytes(), &p3); err != nil {
		t.Fatal(err)
	}
	items3, _ := p3["items"].([]any)
	if len(items3) != 1 || int(p3["page"].(float64)) != 3 {
		t.Fatalf("page3 %#v", p3)
	}
}
