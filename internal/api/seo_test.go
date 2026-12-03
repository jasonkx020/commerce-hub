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

func TestSEOEndpointsAndHeadInjection(t *testing.T) {
	dir := t.TempDir()
	panelPath, err := config.ResolvePanelPath(dir, "seo-entry-secret-xxxx")
	if err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(filepath.Join(dir, "commerce.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	cfg := config.Config{
		DataDir:    dir,
		PublicBase: "https://shop.example",
		PanelPath:  panelPath,
	}
	h := New(cfg, store, nil, nil).Handler()

	robots := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
	req.Host = "shop.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	h.ServeHTTP(robots, req)
	if robots.Code != 200 {
		t.Fatalf("robots %d", robots.Code)
	}
	body := robots.Body.String()
	if !strings.Contains(body, "Sitemap: https://shop.example/sitemap.xml") {
		t.Fatalf("robots missing absolute sitemap: %s", body)
	}
	if !strings.Contains(body, "Disallow: /api/") {
		t.Fatalf("robots missing api disallow: %s", body)
	}

	sm := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	req.Host = "shop.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	h.ServeHTTP(sm, req)
	if sm.Code != 200 {
		t.Fatalf("sitemap %d", sm.Code)
	}
	smBody := sm.Body.String()
	for _, want := range []string{
		"<loc>https://shop.example/</loc>",
		"<loc>https://shop.example/memo</loc>",
		"<loc>https://shop.example/lumen/download</loc>",
		"<loc>https://shop.example/ime/support</loc>",
	} {
		if !strings.Contains(smBody, want) {
			t.Fatalf("sitemap missing %s\n%s", want, smBody)
		}
	}
	if strings.Contains(smBody, "/success") || strings.Contains(smBody, "/buy") {
		t.Fatalf("sitemap should exclude success/buy: %s", smBody)
	}

	llms := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/llms.txt", nil)
	h.ServeHTTP(llms, req)
	if llms.Code != 200 {
		t.Fatalf("llms %d", llms.Code)
	}
	if !strings.Contains(llms.Body.String(), "密笺") || !strings.Contains(llms.Body.String(), "/memo") {
		t.Fatalf("llms content: %s", llms.Body.String())
	}

	well := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/.well-known/llms.txt", nil)
	h.ServeHTTP(well, req)
	if well.Code != 200 {
		t.Fatalf("well-known llms %d", well.Code)
	}

	home := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "shop.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	h.ServeHTTP(home, req)
	if home.Code != 200 {
		t.Fatalf("home %d", home.Code)
	}
	homeBody := home.Body.String()
	for _, want := range []string{
		`rel="canonical" href="https://shop.example/"`,
		`property="og:url" content="https://shop.example/"`,
		`application/ld+json`,
		`"@type": "WebSite"`,
		"https://shop.example/memo",
		`class="seo-links"`,
	} {
		if !strings.Contains(homeBody, want) {
			t.Fatalf("home missing %q", want)
		}
	}
	if strings.Contains(homeBody, "__PUBLIC_BASE__") {
		t.Fatal("home still has PUBLIC_BASE placeholder")
	}

	memo := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/memo", nil)
	req.Host = "shop.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	h.ServeHTTP(memo, req)
	if memo.Code != 200 {
		t.Fatalf("memo %d", memo.Code)
	}
	memoBody := memo.Body.String()
	for _, want := range []string{
		`rel="canonical" href="https://shop.example/memo"`,
		`"@type": "SoftwareApplication"`,
		`"@type": "FAQPage"`,
		`class="seo-links"`,
	} {
		if !strings.Contains(memoBody, want) {
			t.Fatalf("memo missing %q", want)
		}
	}

	success := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/memo/success", nil)
	req.Host = "shop.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	h.ServeHTTP(success, req)
	if success.Code != 200 {
		t.Fatalf("success %d", success.Code)
	}
	if !strings.Contains(success.Body.String(), `content="noindex, nofollow"`) {
		t.Fatalf("success should be noindex: %s", success.Body.String())
	}
}

func TestInjectSEOHead(t *testing.T) {
	in := []byte(`<!DOCTYPE html><html><head><title>t</title>
<script type="application/ld+json">{"url":"__PUBLIC_BASE__/memo"}</script>
</head><body></body></html>`)
	out := string(injectSEOHead(in, "https://example.test", "/memo/", false))
	if !strings.Contains(out, `href="https://example.test/memo"`) {
		t.Fatalf("canonical: %s", out)
	}
	if !strings.Contains(out, `"url":"https://example.test/memo"`) {
		t.Fatalf("json-ld base: %s", out)
	}
	if strings.Contains(out, "noindex") {
		t.Fatal("unexpected noindex")
	}
	outNI := string(injectSEOHead(in, "https://example.test", "/memo/success", true))
	if !strings.Contains(outNI, `content="noindex, nofollow"`) {
		t.Fatalf("expected noindex: %s", outNI)
	}
}
