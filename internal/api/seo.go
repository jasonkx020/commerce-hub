package api

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

var sitemapPaths = []string{
	"/",
	"/privacy",
	"/terms",
	"/memo",
	"/memo/download",
	"/memo/privacy",
	"/memo/support",
	"/memo/terms",
	"/lumen",
	"/lumen/download",
	"/lumen/privacy",
	"/lumen/support",
	"/lumen/terms",
	"/ime",
	"/ime/download",
	"/ime/privacy",
	"/ime/support",
	"/ime/terms",
}

func canonicalPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return "/"
	}
	return strings.TrimRight(p, "/")
}

func isNoindexHTML(name string) bool {
	name = strings.ReplaceAll(name, "\\", "/")
	return strings.HasSuffix(name, "/success.html")
}

func (s *Server) robotsTxt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	base := s.requestBase(r)
	body := fmt.Sprintf("User-agent: *\nAllow: /\n\nDisallow: /api/\nDisallow: /pay/\n\nSitemap: %s/sitemap.xml\n", base)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(body))
}

func (s *Server) sitemapXML(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	base := s.requestBase(r)
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, p := range sitemapPaths {
		loc := base + p
		if p == "/" {
			loc = base + "/"
		}
		b.WriteString("  <url><loc>")
		b.WriteString(xmlEscape(loc))
		b.WriteString("</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) llmsTxt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	data, err := fs.ReadFile(s.Web, "llms.txt")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(data)
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}

func injectSEOHead(html []byte, base, path string, noindex bool) []byte {
	base = strings.TrimRight(base, "/")
	path = canonicalPath(path)
	abs := base + path
	if path == "/" {
		abs = base + "/"
	}
	html = bytes.ReplaceAll(html, []byte("__PUBLIC_BASE__"), []byte(base))

	var inj strings.Builder
	inj.WriteString("\n  <link rel=\"canonical\" href=\"")
	inj.WriteString(abs)
	inj.WriteString("\" />\n")
	inj.WriteString("  <meta property=\"og:url\" content=\"")
	inj.WriteString(abs)
	inj.WriteString("\" />\n")
	inj.WriteString("  <meta property=\"og:image\" content=\"")
	inj.WriteString(base)
	inj.WriteString("/shared/favicon.svg\" />\n")
	inj.WriteString("  <meta name=\"twitter:image\" content=\"")
	inj.WriteString(base)
	inj.WriteString("/shared/favicon.svg\" />\n")
	if noindex {
		inj.WriteString("  <meta name=\"robots\" content=\"noindex, nofollow\" />\n")
	}

	lower := bytes.ToLower(html)
	idx := bytes.LastIndex(lower, []byte("</head>"))
	if idx < 0 {
		return html
	}
	out := make([]byte, 0, len(html)+inj.Len())
	out = append(out, html[:idx]...)
	out = append(out, []byte(inj.String())...)
	out = append(out, html[idx:]...)
	return out
}
