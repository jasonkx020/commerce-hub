package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/memo-rs/commerce-hub/internal/config"
	"github.com/memo-rs/commerce-hub/internal/db"
)

func TestMultiOSReleaseAndFeedback(t *testing.T) {
	dir := t.TempDir()
	panelPath, err := config.ResolvePanelPath(dir, "release-feedback-secret")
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
		t.Fatal("no session cookie")
	}

	publish := func(osName, version, filename, body string) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("product_code", "memo")
		_ = w.WriteField("os", osName)
		_ = w.WriteField("version", version)
		_ = w.WriteField("changelog", "notes "+osName)
		fw, err := w.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(body))
		_ = w.Close()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, panelPath+"/api/releases", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.AddCookie(cookie)
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("publish %s %d %s", osName, rec.Code, rec.Body.String())
		}
	}
	publish("windows", "1.0.0", "memo.exe", "win-bytes")
	publish("macos", "1.0.1", "memo.dmg", "mac-bytes")
	publish("linux", "1.0.2", "memo.AppImage", "linux-bytes")
	publish("windows", "1.1.0", "memo.exe", "win-newer")

	latest := httptest.NewRecorder()
	latestReq := httptest.NewRequest(http.MethodGet, "/api/v1/products/memo/latest.json", nil)
	latestReq.Host = "shop.example"
	latestReq.Header.Set("X-Forwarded-Proto", "https")
	h.ServeHTTP(latest, latestReq)
	if latest.Code != 200 {
		t.Fatalf("latest %d %s", latest.Code, latest.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(latest.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["version"] != "1.1.0" {
		t.Fatalf("primary version %#v", payload["version"])
	}
	wantPrefix := "https://shop.example/api/v1/products/memo/download/latest"
	if du, _ := payload["download_url"].(string); !strings.HasPrefix(du, wantPrefix) {
		t.Fatalf("download_url %q want prefix %q", du, wantPrefix)
	}
	plats, _ := payload["platforms"].([]any)
	if len(plats) != 3 {
		t.Fatalf("platforms %#v", payload["platforms"])
	}
	for _, raw := range plats {
		p, _ := raw.(map[string]any)
		du, _ := p["download_url"].(string)
		if !strings.HasPrefix(du, wantPrefix) {
			t.Fatalf("platform download_url %q want prefix %q", du, wantPrefix)
		}
	}

	for _, tc := range []struct {
		os  string
		ver string
	}{
		{"windows", "1.1.0"},
		{"macos", "1.0.1"},
		{"linux", "1.0.2"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/products/memo/download/latest?os="+tc.os, nil))
		if rec.Code != 200 {
			t.Fatalf("download %s %d", tc.os, rec.Code)
		}
	}

	hist := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/releases?product=memo", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(hist, req)
	if hist.Code != 200 {
		t.Fatalf("history %d", hist.Code)
	}
	var list []map[string]any
	if err := json.Unmarshal(hist.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 4 {
		t.Fatalf("history len %d", len(list))
	}
	if _, ok := list[0]["file_path"]; ok {
		t.Fatal("file_path should not be exposed")
	}

	var oldWindowsID int64
	for _, row := range list {
		if row["os"] == "windows" && row["version"] == "1.0.0" {
			oldWindowsID = int64(row["id"].(float64))
		}
	}
	if oldWindowsID == 0 {
		t.Fatal("old windows release missing")
	}
	del := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, panelPath+"/api/releases/"+strconv.FormatInt(oldWindowsID, 10)+"/delete", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(del, req)
	if del.Code != 200 {
		t.Fatalf("delete %d %s", del.Code, del.Body.String())
	}
	latestAfter := httptest.NewRecorder()
	h.ServeHTTP(latestAfter, httptest.NewRequest(http.MethodGet, "/api/v1/products/memo/latest.json", nil))
	if latestAfter.Code != 200 {
		t.Fatalf("latest after delete %d", latestAfter.Code)
	}
	payload = map[string]any{}
	if err := json.Unmarshal(latestAfter.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["version"] != "1.1.0" {
		t.Fatalf("latest after delete %#v", payload["version"])
	}
	dl := httptest.NewRecorder()
	h.ServeHTTP(dl, httptest.NewRequest(http.MethodGet, "/api/v1/products/memo/download/latest?os=windows", nil))
	if dl.Code != 200 || !strings.Contains(dl.Header().Get("Content-Disposition"), "memo.exe") {
		t.Fatalf("download after delete status=%d cd=%q body=%q", dl.Code, dl.Header().Get("Content-Disposition"), dl.Body.String())
	}
	if strings.Contains(dl.Body.String(), "smoke") {
		t.Fatal("download still serves smoke package")
	}

	fb := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/feedback", strings.NewReader(`{"product":"memo","kind":"bug","os":"linux","contact":"a@b.c","body":"sync fails","app_version":"1.2.3"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(fb, req)
	if fb.Code != 200 {
		t.Fatalf("feedback %d %s", fb.Code, fb.Body.String())
	}

	fbIdea := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/feedback", strings.NewReader(`{"product":"lumen","os":"windows","body":"want themes"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(fbIdea, req)
	if fbIdea.Code != 200 {
		t.Fatalf("feedback default kind %d %s", fbIdea.Code, fbIdea.Body.String())
	}

	fbBad := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/feedback", strings.NewReader(`{"product":"memo","kind":"nope","body":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(fbBad, req)
	if fbBad.Code != 400 {
		t.Fatalf("invalid kind want 400 got %d", fbBad.Code)
	}

	inbox := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/feedback?product=memo", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(inbox, req)
	if inbox.Code != 200 {
		t.Fatalf("inbox %d", inbox.Code)
	}
	var feedbackPage map[string]any
	if err := json.Unmarshal(inbox.Body.Bytes(), &feedbackPage); err != nil {
		t.Fatal(err)
	}
	feedback, _ := feedbackPage["items"].([]any)
	if len(feedback) != 1 {
		t.Fatalf("feedback %#v", feedbackPage)
	}
	firstFB, _ := feedback[0].(map[string]any)
	if firstFB["status"] != "new" || firstFB["kind"] != "bug" || firstFB["app_version"] != "1.2.3" {
		t.Fatalf("feedback %#v", feedbackPage)
	}
	id := int64(firstFB["id"].(float64))

	inboxAll := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/feedback", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(inboxAll, req)
	if inboxAll.Code != 200 {
		t.Fatalf("inbox all %d", inboxAll.Code)
	}
	var allPage map[string]any
	if err := json.Unmarshal(inboxAll.Body.Bytes(), &allPage); err != nil {
		t.Fatal(err)
	}
	all, _ := allPage["items"].([]any)
	if len(all) != 2 {
		t.Fatalf("want 2 feedback got %#v", allPage)
	}
	var lumenFound bool
	for _, rowAny := range all {
		row, _ := rowAny.(map[string]any)
		if row["product"] == "lumen" {
			lumenFound = true
			if row["kind"] != "other" {
				t.Fatalf("default kind %#v", row)
			}
		}
	}
	if !lumenFound {
		t.Fatalf("missing lumen row %#v", all)
	}

	histNew := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/feedback/"+strconv.FormatInt(id, 10)+"/history", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(histNew, req)
	if histNew.Code != 200 {
		t.Fatalf("history new %d %s", histNew.Code, histNew.Body.String())
	}
	var events []map[string]any
	if err := json.Unmarshal(histNew.Body.Bytes(), &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0]["action"] != "created" || events[0]["actor"] != "public" || events[0]["to_status"] != "new" {
		t.Fatalf("created event %#v", events)
	}

	done := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, panelPath+"/api/feedback/"+strconv.FormatInt(id, 10)+"/done", strings.NewReader(`{"note":"已复现并修复"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	h.ServeHTTP(done, req)
	if done.Code != 200 {
		t.Fatalf("done %d %s", done.Code, done.Body.String())
	}

	histDone := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, panelPath+"/api/feedback/"+strconv.FormatInt(id, 10)+"/history", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(histDone, req)
	if histDone.Code != 200 {
		t.Fatalf("history done %d %s", histDone.Code, histDone.Body.String())
	}
	events = nil
	if err := json.Unmarshal(histDone.Body.Bytes(), &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("want 2 events got %#v", events)
	}
	chg := events[1]
	if chg["action"] != "status_changed" || chg["from_status"] != "new" || chg["to_status"] != "done" || chg["actor"] != "admin" || chg["note"] != "已复现并修复" {
		t.Fatalf("status_changed %#v", chg)
	}
}
