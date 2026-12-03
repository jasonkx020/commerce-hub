package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/memo-rs/commerce-hub/internal/config"
	"github.com/memo-rs/commerce-hub/internal/db"
)

func TestVisitAndDownloadStats(t *testing.T) {
	dir := t.TempDir()
	panelPath, err := config.ResolvePanelPath(dir, "stats-entry-secret-xx")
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
	if err := store.SeedProducts(); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		DataDir:    dir,
		PublicBase: "http://127.0.0.1:8080",
		PanelPath:  panelPath,
	}
	h := New(cfg, store, nil, nil).Handler()

	home := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/memo/", nil)
	req.RemoteAddr = "203.0.113.10:51234"
	req.Header.Set("User-Agent", "stats-test-agent")
	h.ServeHTTP(home, req)
	if home.Code != 200 {
		t.Fatalf("home %d", home.Code)
	}

	login := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, panelPath+"/api/login", strings.NewReader(`{"password":"pass-word-1234"}`))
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
		t.Fatal("no session cookie")
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("product_code", "memo")
	_ = mw.WriteField("os", "windows")
	_ = mw.WriteField("version", "1.0.0")
	_ = mw.WriteField("changelog", "stats")
	fw, err := mw.CreateFormFile("file", "memo.exe")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("pkg-bytes"))
	_ = mw.Close()
	pub := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, panelPath+"/api/releases", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(cookie)
	h.ServeHTTP(pub, req)
	if pub.Code != 200 {
		t.Fatalf("publish %d %s", pub.Code, pub.Body.String())
	}

	dl := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/products/memo/download/latest?os=windows", nil)
	req.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.1")
	req.Header.Set("User-Agent", "dl-agent")
	h.ServeHTTP(dl, req)
	if dl.Code != 200 {
		t.Fatalf("download %d", dl.Code)
	}

	visits := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/stats/visits?product=memo", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(visits, req)
	if visits.Code != 200 {
		t.Fatalf("visits %d %s", visits.Code, visits.Body.String())
	}
	var visitPage map[string]any
	if err := json.Unmarshal(visits.Body.Bytes(), &visitPage); err != nil {
		t.Fatal(err)
	}
	visitList, _ := visitPage["items"].([]any)
	if len(visitList) < 1 {
		t.Fatalf("visits %#v", visitPage)
	}
	firstVisit, _ := visitList[0].(map[string]any)
	if firstVisit["ip"] != "203.0.113.10" || firstVisit["product"] != "memo" {
		t.Fatalf("visits %#v", visitPage)
	}

	downloads := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/stats/downloads?product=memo", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(downloads, req)
	if downloads.Code != 200 {
		t.Fatalf("downloads %d %s", downloads.Code, downloads.Body.String())
	}
	var dlPage map[string]any
	if err := json.Unmarshal(downloads.Body.Bytes(), &dlPage); err != nil {
		t.Fatal(err)
	}
	dlList, _ := dlPage["items"].([]any)
	if len(dlList) != 1 {
		t.Fatalf("downloads %#v", dlPage)
	}
	firstDL, _ := dlList[0].(map[string]any)
	if firstDL["ip"] != "198.51.100.7" || firstDL["os"] != "windows" {
		t.Fatalf("downloads %#v", dlPage)
	}
}
