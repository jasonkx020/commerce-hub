package api

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/memo-rs/commerce-hub/internal/config"
	"github.com/memo-rs/commerce-hub/internal/db"
	"github.com/memo-rs/commerce-hub/internal/license"
	"github.com/memo-rs/commerce-hub/internal/mail"
	"github.com/memo-rs/commerce-hub/internal/models"
	"github.com/memo-rs/commerce-hub/internal/panel"
	"github.com/memo-rs/commerce-hub/web"
)

type Server struct {
	Cfg    config.Config
	Store  *db.Store
	Keys   license.KeyStore
	Mailer mail.Mailer
	Web    fs.FS

	sessions sync.Map // token -> expiry
}

func New(cfg config.Config, store *db.Store, mailer mail.Mailer, webFS fs.FS) *Server {
	if webFS == nil {
		webFS = web.FS
	}
	return &Server{
		Cfg:    cfg,
		Store:  store,
		Keys:   license.KeyStore{Dir: cfg.KeysDir()},
		Mailer: mailer,
		Web:    webFS,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// static sites
	for _, code := range []string{"memo", "lumen", "ime"} {
		code := code
		mux.HandleFunc("/"+code, s.sitePage(code, "index.html"))
		mux.HandleFunc("/"+code+"/", s.sitePage(code, "index.html"))
		mux.HandleFunc("/"+code+"/buy", s.redirectToDownload(code))
		mux.HandleFunc("/"+code+"/download", s.sitePage(code, "download.html"))
		mux.HandleFunc("/"+code+"/privacy", s.sitePage(code, "privacy.html"))
		mux.HandleFunc("/"+code+"/support", s.sitePage(code, "support.html"))
		mux.HandleFunc("/"+code+"/success", s.sitePage(code, "success.html"))
		mux.HandleFunc("/"+code+"/terms", s.sitePage(code, "terms.html"))
	}
	shared, err := fs.Sub(s.Web, "shared")
	if err != nil {
		panic("web: missing shared/: " + err.Error())
	}
	mux.Handle("/shared/", http.StripPrefix("/shared/", http.FileServer(http.FS(shared))))

	mux.HandleFunc("/api/v1/products/", s.handleProductsAPI)
	mux.HandleFunc("/api/v1/orders", s.createOrder)
	mux.HandleFunc("/api/v1/orders/", s.handleOrdersAPI)
	mux.HandleFunc("/api/v1/payments/mock/confirm", s.mockConfirm)
	mux.HandleFunc("/api/v1/licenses/download/", s.downloadLicense)
	mux.HandleFunc("/api/v1/feedback", s.createFeedback)
	mux.HandleFunc("/pay/", s.payPage)
	s.mountPanel(mux)

	mux.HandleFunc("/robots.txt", s.robotsTxt)
	mux.HandleFunc("/sitemap.xml", s.sitemapXML)
	mux.HandleFunc("/llms.txt", s.llmsTxt)
	mux.HandleFunc("/.well-known/llms.txt", s.llmsTxt)

	mux.HandleFunc("/privacy", s.serveWebFile("privacy.html"))
	mux.HandleFunc("/terms", s.serveWebFile("terms.html"))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			s.serveWeb(w, r, "index.html")
			return
		}
		http.NotFound(w, r)
	})
	return mux
}

func (s *Server) sitePage(code, file string) http.HandlerFunc {
	name := code + "/" + file
	return s.serveWebFile(name)
}

func (s *Server) redirectToDownload(code string) http.HandlerFunc {
	target := "/" + code + "/download"
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusFound)
	}
}

func (s *Server) serveWebFile(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.serveWeb(w, r, name)
	}
}

func (s *Server) serveWeb(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method == http.MethodGet {
		s.recordVisit(r, r.URL.Path, productFromWebName(name))
	}
	if strings.HasSuffix(strings.ToLower(name), ".html") {
		data, err := fs.ReadFile(s.Web, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		out := injectSEOHead(data, s.requestBase(r), r.URL.Path, isNoindexHTML(name))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(out)
		return
	}
	http.ServeFileFS(w, r, s.Web, name)
}

func productFromWebName(name string) string {
	name = strings.Trim(strings.ReplaceAll(name, "\\", "/"), "/")
	parts := strings.Split(name, "/")
	if len(parts) == 0 {
		return ""
	}
	switch parts[0] {
	case "memo", "lumen", "ime":
		return parts[0]
	default:
		return ""
	}
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return string(rs[:max])
}

func (s *Server) recordVisit(r *http.Request, path, product string) {
	if s.Store == nil {
		return
	}
	path = strings.TrimSpace(path)
	if path == "" {
		path = "/"
	}
	_, _ = s.Store.CreateSiteVisit(models.SiteVisit{
		Path:      path,
		Product:   product,
		IP:        clientIP(r),
		UserAgent: truncateRunes(r.UserAgent(), 512),
		CreatedAt: models.Now(),
	})
}

func (s *Server) recordDownload(r *http.Request, product string, rel *models.Release, filename string) {
	if s.Store == nil || rel == nil {
		return
	}
	_, _ = s.Store.CreateDownloadEvent(models.DownloadEvent{
		Product:   product,
		OS:        rel.OS,
		Version:   rel.Version,
		Filename:  filename,
		IP:        clientIP(r),
		UserAgent: truncateRunes(r.UserAgent(), 512),
		CreatedAt: models.Now(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *Server) handleProductsAPI(w http.ResponseWriter, r *http.Request) {
	// /api/v1/products/{code}/skus|latest.json|download/latest
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/products/"), "/")
	if len(parts) < 1 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	code := parts[0]
	if len(parts) == 1 {
		p, err := s.Store.GetProduct(code)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, p)
		return
	}
	switch parts[1] {
	case "skus":
		skus, err := s.Store.ListSkus(code, true)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, skus)
	case "latest.json":
		platforms, err := s.Store.ListLatestByOS(code)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		usable := make([]models.Release, 0, len(platforms))
		for _, rel := range platforms {
			if _, _, ok := s.releaseDownload(&rel, nil); ok {
				usable = append(usable, rel)
			}
		}
		if len(usable) == 0 {
			writeJSON(w, 404, map[string]string{"error": "no release"})
			return
		}
		base := s.requestBase(r)
		plat := make([]map[string]any, 0, len(usable))
		for _, rel := range usable {
			_, name, _ := s.releaseDownload(&rel, nil)
			if name == "" {
				name = rel.Filename
			}
			plat = append(plat, map[string]any{
				"os":           rel.OS,
				"version":      rel.Version,
				"filename":     name,
				"notes":        rel.Changelog,
				"sha256":       rel.SHA256,
				"download_url": base + "/api/v1/products/" + code + "/download/latest?os=" + rel.OS,
				"published_at": rel.PublishedAt,
			})
		}
		primary := usable[0]
		for _, rel := range usable {
			if rel.OS == "windows" {
				primary = rel
				break
			}
		}
		writeJSON(w, 200, map[string]any{
			"version":      primary.Version,
			"os":           primary.OS,
			"download_url": base + "/api/v1/products/" + code + "/download/latest?os=" + primary.OS,
			"notes":        primary.Changelog,
			"sha256":       primary.SHA256,
			"platforms":    plat,
		})
	case "download":
		if len(parts) >= 3 && parts[2] == "latest" {
			osName := normalizeOS(r.URL.Query().Get("os"))
			var rel *models.Release
			var err error
			if osName != "" {
				rel, err = s.Store.LatestReleaseForOS(code, osName)
			} else {
				rel, err = s.Store.LatestRelease(code)
			}
			path, name, ok := s.releaseDownload(rel, err)
			if !ok {
				http.Error(w, "no file", 404)
				return
			}
			if r.Method == http.MethodGet {
				s.recordDownload(r, code, rel, name)
			}
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFile(w, r, path)
			return
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

type createOrderReq struct {
	ProductCode string `json:"product_code"`
	SkuID       string `json:"sku_id"`
	Licensee    string `json:"licensee"`
	Email       string `json:"email"`
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var req createOrderReq
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad json"})
		return
	}
	req.Licensee = strings.TrimSpace(req.Licensee)
	req.Email = strings.TrimSpace(req.Email)
	if req.ProductCode == "" || req.SkuID == "" || req.Licensee == "" || req.Email == "" || !strings.Contains(req.Email, "@") {
		writeJSON(w, 400, map[string]string{"error": "product_code, sku_id, licensee, email required"})
		return
	}
	sk, err := s.Store.GetSku(req.SkuID)
	if err != nil || sk.ProductCode != req.ProductCode || !sk.Active {
		writeJSON(w, 400, map[string]string{"error": "invalid sku"})
		return
	}
	o := models.Order{
		ID:          db.MustID("ord"),
		ProductCode: req.ProductCode,
		SkuID:       sk.ID,
		Licensee:    req.Licensee,
		Email:       req.Email,
		AmountCents: sk.PriceCents,
		Status:      "pending_payment",
		CreatedAt:   models.Now(),
		EmailStatus: "pending",
	}
	if err := s.Store.CreateOrder(o); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"order_id": o.ID,
		"pay_url":  s.requestBase(r) + "/pay/" + o.ID,
		"amount":   sk.PriceCents,
		"currency": sk.Currency,
	})
}

func (s *Server) handleOrdersAPI(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/orders/")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	if len(parts) == 1 {
		o, err := s.Store.GetOrder(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, o)
		return
	}
	if parts[1] == "result" {
		o, err := s.Store.GetOrder(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		out := map[string]any{
			"order":        o,
			"mail_driver":  s.Mailer.Driver(),
			"download_url": "",
		}
		if lic, err := s.Store.LicenseByOrder(id); err == nil {
			out["download_url"] = s.requestBase(r) + "/api/v1/licenses/download/" + lic.DownloadToken
			out["license_id"] = lic.ID
		}
		writeJSON(w, 200, out)
		return
	}
	http.NotFound(w, r)
}

func (s *Server) payPage(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/pay/")
	o, err := s.Store.GetOrder(id)
	if err != nil {
		http.Error(w, "order not found", 404)
		return
	}
	p, _ := s.Store.GetProduct(o.ProductCode)
	name := o.ProductCode
	if p != nil {
		name = p.Name
	}
	orderJS, _ := json.Marshal(o.ID)
	productJS, _ := json.Marshal(o.ProductCode)
	amount := fmt.Sprintf("%.2f", float64(o.AmountCents)/100)
	page := `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>收银台</title>
<link rel="stylesheet" href="/shared/site.css"></head>
<body class="pay" data-product="` + html.EscapeString(o.ProductCode) + `">
<main class="card pay-card">
  <p class="badge">演示收银台 · 不会真实扣款</p>
  <h1>确认订单</h1>
  <dl class="pay-meta">
    <div><dt>产品</dt><dd>` + html.EscapeString(name) + `</dd></div>
    <div><dt>订单</dt><dd>` + html.EscapeString(o.ID) + `</dd></div>
    <div><dt>金额</dt><dd class="price">¥` + amount + `</dd></div>
    <div><dt>被授权人</dt><dd>` + html.EscapeString(o.Licensee) + `</dd></div>
    <div><dt>邮箱</dt><dd>` + html.EscapeString(o.Email) + `</dd></div>
  </dl>
  <p class="muted">确认后会签发 license.json。当前没有接入真实支付，不会从银行卡或支付账户划款。</p>
  <button class="btn" id="pay" type="button">确认并签发授权</button>
  <p id="msg" class="error"></p>
  <p><a href="/` + html.EscapeString(o.ProductCode) + `/buy">返回购买页</a></p>
</main>
<script>
document.getElementById("pay").onclick = async () => {
  const btn = document.getElementById("pay");
  const msg = document.getElementById("msg");
  btn.disabled = true;
  msg.textContent = "正在签发授权…";
  try {
    const r = await fetch("/api/v1/payments/mock/confirm", {
      method: "POST",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({order_id:` + string(orderJS) + `})
    });
    const j = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(j.error || "确认失败");
    location.href = "/" + ` + string(productJS) + ` + "/success?order_id=" + encodeURIComponent(` + string(orderJS) + `);
  } catch (e) {
    msg.textContent = e.message;
    btn.disabled = false;
  }
};
</script></body></html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(page))
}

type mockConfirmReq struct {
	OrderID string `json:"order_id"`
}

func (s *Server) mockConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var req mockConfirmReq
	if err := readJSON(r, &req); err != nil || req.OrderID == "" {
		writeJSON(w, 400, map[string]string{"error": "order_id required"})
		return
	}
	if err := s.fulfillPaid(req.OrderID, "mock", "MOCK-"+req.OrderID, `{"mock":true}`); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) fulfillPaid(orderID, provider, tradeNo, raw string) error {
	o, err := s.Store.GetOrder(orderID)
	if err != nil {
		return err
	}
	// idempotent payment record
	if !s.Store.HasPaidPayment(orderID) {
		_ = s.Store.CreatePayment(models.Payment{
			ID: db.MustID("pay"), OrderID: orderID, Provider: provider,
			ProviderTradeNo: tradeNo, Status: "paid", RawNotify: raw, CreatedAt: models.Now(),
		})
	}
	now := models.Now()
	if o.Status == "pending_payment" || o.Status == "created" {
		_ = s.Store.UpdateOrderStatus(orderID, "paid", &now)
	}
	// already fulfilled?
	if _, err := s.Store.LicenseByOrder(orderID); err == nil {
		o2, _ := s.Store.GetOrder(orderID)
		if o2 != nil && o2.EmailStatus != "sent" {
			_ = s.sendLicenseMail(orderID)
		}
		return nil
	}
	sk, err := s.Store.GetSku(o.SkuID)
	if err != nil {
		_ = s.Store.SetOrderFulfillError(orderID, err.Error())
		return err
	}
	expires := db.ExpiresFromDuration(sk.DurationDays)
	info, rawJSON, _, err := license.SignProduct(s.Keys, o.ProductCode, o.Licensee, sk.Edition, expires)
	if err != nil {
		_ = s.Store.SetOrderFulfillError(orderID, err.Error())
		return err
	}
	token, err := license.RandomToken()
	if err != nil {
		return err
	}
	expStr := ""
	if info.Expires != nil {
		expStr = *info.Expires
	}
	lic := models.License{
		ID: db.MustID("lic"), OrderID: orderID, ProductCode: o.ProductCode,
		Licensee: o.Licensee, Edition: sk.Edition, Expires: expStr, Sig: info.Sig,
		DownloadToken: token, Status: "active", CreatedAt: models.Now(), JSONBody: string(rawJSON),
	}
	if err := s.Store.CreateLicense(lic); err != nil {
		_ = s.Store.SetOrderFulfillError(orderID, err.Error())
		return err
	}
	_ = s.Store.SetOrderFulfilled(orderID)
	return s.sendLicenseMail(orderID)
}

func (s *Server) sendLicenseMail(orderID string) error {
	o, err := s.Store.GetOrder(orderID)
	if err != nil {
		return err
	}
	lic, err := s.Store.LicenseByOrder(orderID)
	if err != nil {
		return err
	}
	p, _ := s.Store.GetProduct(o.ProductCode)
	name := o.ProductCode
	if p != nil {
		name = p.Name
	}
	url := s.Cfg.PublicBase + "/api/v1/licenses/download/" + lic.DownloadToken
	msg := mail.LicenseEmail(name, lic.Licensee, lic.Edition, lic.Expires, url, []byte(lic.JSONBody))
	msg.To = o.Email
	if err := s.Mailer.Send(msg); err != nil {
		_ = s.Store.SetOrderEmail(orderID, "failed", err.Error())
		return err
	}
	return s.Store.SetOrderEmail(orderID, "sent", "")
}

func (s *Server) downloadLicense(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.URL.Path, "/api/v1/licenses/download/")
	lic, err := s.Store.LicenseByToken(token)
	if err != nil || lic.Status != "active" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="license.json"`)
	_, _ = w.Write([]byte(lic.JSONBody))
}

func (s *Server) mountPanel(mux *http.ServeMux) {
	p := s.Cfg.PanelPath
	if p == "" || p == "/" || strings.Contains(p, "admin") {
		panic("panel path is not configured")
	}
	mux.HandleFunc(p, s.panelDispatch)
	mux.HandleFunc(p+"/", s.panelDispatch)
}

func (s *Server) panelDispatch(w http.ResponseWriter, r *http.Request) {
	rel := strings.Trim(strings.TrimPrefix(r.URL.Path, s.Cfg.PanelPath), "/")
	switch {
	case rel == "":
		s.servePanelAsset(w, r, "page.html")
	case rel == "assets/app.js":
		s.servePanelAsset(w, r, "app.js")
	case rel == "api/login":
		s.adminLogin(w, r)
	case rel == "api/products":
		s.adminProducts(w, r)
	case rel == "api/orders":
		s.adminOrders(w, r)
	case strings.HasPrefix(rel, "api/orders/"):
		s.adminOrderAction(w, r)
	case rel == "api/licenses":
		s.adminLicenses(w, r)
	case strings.HasPrefix(rel, "api/licenses/"):
		s.adminLicenseAction(w, r)
	case rel == "api/releases":
		s.adminReleases(w, r)
	case strings.HasPrefix(rel, "api/releases/"):
		s.adminReleaseAction(w, r)
	case rel == "api/gift":
		s.adminGift(w, r)
	case rel == "api/feedback":
		s.adminFeedback(w, r)
	case strings.HasPrefix(rel, "api/feedback/"):
		s.adminFeedbackAction(w, r)
	case rel == "api/stats/visits":
		s.adminStatsVisits(w, r)
	case rel == "api/stats/downloads":
		s.adminStatsDownloads(w, r)
	default:
		http.NotFound(w, r)
	}
}

func normalizeOS(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "windows", "win":
		return "windows"
	case "macos", "mac", "darwin", "osx":
		return "macos"
	case "linux":
		return "linux"
	default:
		return ""
	}
}

// requestBase builds an absolute origin from the incoming request (proxy-aware).
// Falls back to COMMERCE_PUBLIC_BASE when Host is missing.
func (s *Server) requestBase(r *http.Request) string {
	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = strings.TrimSpace(r.Host)
	}
	if i := strings.IndexByte(host, ','); i >= 0 {
		host = strings.TrimSpace(host[:i])
	}
	if host == "" {
		return s.Cfg.PublicBase
	}

	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if i := strings.IndexByte(proto, ','); i >= 0 {
		proto = strings.TrimSpace(proto[:i])
	}
	proto = strings.ToLower(proto)
	switch proto {
	case "http", "https":
	default:
		if r.TLS != nil {
			proto = "https"
		} else if strings.HasPrefix(strings.ToLower(s.Cfg.PublicBase), "https://") {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	return proto + "://" + host
}

func (s *Server) resolveReleasePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) {
		return p
	}
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
		return p
	}
	// historical rows store paths like data/releases/...
	cleaned := filepath.Clean(p)
	underData := filepath.Join(s.Cfg.DataDir, strings.TrimPrefix(filepath.ToSlash(cleaned), "data/"))
	if st, err := os.Stat(underData); err == nil && !st.IsDir() {
		if abs, err := filepath.Abs(underData); err == nil {
			return abs
		}
		return underData
	}
	underRel := filepath.Join(s.Cfg.ReleasesDir(), filepath.Base(cleaned))
	if st, err := os.Stat(underRel); err == nil && !st.IsDir() {
		return underRel
	}
	return ""
}

func (s *Server) releaseDownload(rel *models.Release, err error) (path, filename string, ok bool) {
	if err != nil || rel == nil || rel.FilePath == "" {
		return "", "", false
	}
	path = s.resolveReleasePath(rel.FilePath)
	if path == "" {
		return "", "", false
	}
	filename = rel.Filename
	if filename == "" {
		filename = filepath.Base(path)
	}
	// strip version prefix we store as "{version}-{filename}"
	if strings.HasPrefix(filepath.Base(path), rel.Version+"-") && rel.Filename != "" {
		filename = rel.Filename
	}
	return path, sanitizeFilename(filename), true
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "package.bin"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" || out == "." || out == ".." {
		return "package.bin"
	}
	return out
}

func (s *Server) servePanelAsset(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method", 405)
		return
	}
	body, err := panel.Read(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if name == "page.html" {
		base := html.EscapeString(s.Cfg.PanelPath + "/")
		body = bytes.ReplaceAll(body, []byte("{{PANEL_BASE}}"), []byte(base))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func (s *Server) adminAuthed(r *http.Request) bool {
	c, err := r.Cookie("ch_sess")
	if err != nil {
		return false
	}
	if exp, ok := s.sessions.Load(c.Value); ok {
		if t, ok := exp.(time.Time); ok && time.Now().Before(t) {
			return true
		}
	}
	return false
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if s.adminAuthed(r) {
		return true
	}
	writeJSON(w, 401, map[string]string{"error": "unauthorized"})
	return false
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	_ = readJSON(r, &req)
	if !s.Store.CheckAdmin(req.Password) {
		writeJSON(w, 403, map[string]string{"error": "bad password"})
		return
	}
	tok, _ := license.RandomToken()
	s.sessions.Store(tok, time.Now().Add(12*time.Hour))
	secure := r.TLS != nil || strings.HasPrefix(strings.ToLower(s.Cfg.PublicBase), "https://")
	http.SetCookie(w, &http.Cookie{
		Name:     "ch_sess",
		Value:    tok,
		Path:     s.Cfg.PanelPath,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) adminProducts(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		list, err := s.Store.ListProducts()
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, list)
		return
	}
	if r.Method == http.MethodPut {
		var p models.Product
		if err := readJSON(r, &p); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad json"})
			return
		}
		if err := s.Store.UpdateProduct(p); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	http.Error(w, "method", 405)
}

func (s *Server) adminOrders(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	p := parsePage(r)
	list, total, err := s.Store.ListOrders(p.PageSize, p.Offset)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writePage(w, p, total, list)
}

func (s *Server) adminOrderAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, s.Cfg.PanelPath+"/api/orders/")
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	id, action := parts[0], parts[1]
	if action == "resend-email" && r.Method == http.MethodPost {
		if err := s.sendLicenseMail(id); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	if action == "fulfill" && r.Method == http.MethodPost {
		if err := s.fulfillPaid(id, "admin", "ADMIN-"+id, `{"admin":true}`); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	http.NotFound(w, r)
}

func (s *Server) adminLicenses(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	p := parsePage(r)
	list, total, err := s.Store.ListLicenses(p.PageSize, p.Offset)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writePage(w, p, total, list)
}

func (s *Server) adminLicenseAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, s.Cfg.PanelPath+"/api/licenses/")
	parts := strings.Split(rest, "/")
	if len(parts) >= 2 && parts[1] == "revoke" && r.Method == http.MethodPost {
		if err := s.Store.RevokeLicense(parts[0]); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return
	}
	http.NotFound(w, r)
}

func (s *Server) adminReleases(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		code := r.URL.Query().Get("product")
		if code == "" {
			code = "memo"
		}
		list, err := s.Store.ListReleases(code)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if list == nil {
			list = []models.Release{}
		}
		writeJSON(w, 200, list)
		return
	}
	if r.Method == http.MethodPost {
		if err := r.ParseMultipartForm(256 << 20); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		code := r.FormValue("product_code")
		version := strings.TrimSpace(r.FormValue("version"))
		changelog := r.FormValue("changelog")
		osName := normalizeOS(r.FormValue("os"))
		if code == "" || version == "" || osName == "" {
			writeJSON(w, 400, map[string]string{"error": "product_code, version, os required"})
			return
		}
		filePath := ""
		filename := ""
		sum := ""
		f, hdr, err := r.FormFile("file")
		if err == nil {
			defer f.Close()
			filename = sanitizeFilename(hdr.Filename)
			dir := filepath.Join(s.Cfg.ReleasesDir(), code, osName)
			_ = os.MkdirAll(dir, 0o755)
			dstName := version + "-" + filename
			dst := filepath.Join(dir, dstName)
			out, err := os.Create(dst)
			if err != nil {
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			h := sha256.New()
			if _, err := io.Copy(io.MultiWriter(out, h), f); err != nil {
				out.Close()
				writeJSON(w, 500, map[string]string{"error": err.Error()})
				return
			}
			out.Close()
			if abs, err := filepath.Abs(dst); err == nil {
				filePath = abs
			} else {
				filePath = dst
			}
			sum = hex.EncodeToString(h.Sum(nil))
		}
		id, err := s.Store.CreateRelease(models.Release{
			ProductCode: code, OS: osName, Version: version, Channel: "stable",
			FilePath: filePath, Filename: filename, SHA256: sum, Changelog: changelog,
			IsLatest: true, PublishedAt: models.Now(),
		})
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"id": id, "os": osName, "filename": filename, "sha256": sum})
		return
	}
	http.Error(w, "method", 405)
}

func (s *Server) adminReleaseAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, s.Cfg.PanelPath+"/api/releases/")
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[1] != "delete" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	var id int64
	if _, err := fmt.Sscan(parts[0], &id); err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "bad id"})
		return
	}
	rel, err := s.Store.DeleteRelease(id)
	if err != nil {
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if path := s.resolveReleasePath(rel.FilePath); path != "" {
		_ = os.Remove(path)
	} else if rel.FilePath != "" {
		_ = os.Remove(rel.FilePath)
	}
	writeJSON(w, 200, map[string]any{
		"status":  "ok",
		"id":      rel.ID,
		"product": rel.ProductCode,
		"os":      rel.OS,
		"version": rel.Version,
	})
}

func normalizeFeedbackKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "bug", "idea", "other":
		return strings.ToLower(strings.TrimSpace(kind))
	case "":
		return "other"
	default:
		return ""
	}
}

func (s *Server) createFeedback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var req struct {
		Product    string `json:"product"`
		Kind       string `json:"kind"`
		OS         string `json:"os"`
		Contact    string `json:"contact"`
		Body       string `json:"body"`
		AppVersion string `json:"app_version"`
	}
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad json"})
		return
	}
	req.Product = strings.ToLower(strings.TrimSpace(req.Product))
	req.Contact = strings.TrimSpace(req.Contact)
	req.Body = strings.TrimSpace(req.Body)
	req.AppVersion = strings.TrimSpace(req.AppVersion)
	kind := normalizeFeedbackKind(req.Kind)
	if kind == "" {
		writeJSON(w, 400, map[string]string{"error": "invalid kind"})
		return
	}
	osName := normalizeOS(req.OS)
	if req.OS != "" && osName == "" {
		osName = ""
	}
	switch req.Product {
	case "memo", "lumen", "ime":
	default:
		writeJSON(w, 400, map[string]string{"error": "invalid product"})
		return
	}
	if req.Body == "" {
		writeJSON(w, 400, map[string]string{"error": "body required"})
		return
	}
	if len([]rune(req.Body)) > 4000 {
		writeJSON(w, 400, map[string]string{"error": "body too long"})
		return
	}
	if len([]rune(req.Contact)) > 200 {
		writeJSON(w, 400, map[string]string{"error": "contact too long"})
		return
	}
	if len([]rune(req.AppVersion)) > 64 {
		writeJSON(w, 400, map[string]string{"error": "app_version too long"})
		return
	}
	id, err := s.Store.CreateFeedback(models.Feedback{
		Product: req.Product, Kind: kind, OS: osName, Contact: req.Contact, Body: req.Body,
		AppVersion: req.AppVersion, Status: "new", CreatedAt: models.Now(),
	})
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"id": id, "status": "ok"})
}

func (s *Server) adminFeedback(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method", 405)
		return
	}
	p := parsePage(r)
	list, total, err := s.Store.ListFeedback(p.PageSize, p.Offset, r.URL.Query().Get("product"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if list == nil {
		list = []models.Feedback{}
	}
	writePage(w, p, total, list)
}

func (s *Server) adminFeedbackAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, s.Cfg.PanelPath+"/api/feedback/")
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	var id int64
	if _, err := fmt.Sscan(parts[0], &id); err != nil || id <= 0 {
		writeJSON(w, 400, map[string]string{"error": "bad id"})
		return
	}
	switch parts[1] {
	case "history":
		if r.Method != http.MethodGet {
			http.Error(w, "method", 405)
			return
		}
		list, err := s.Store.ListFeedbackEvents(id)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if list == nil {
			list = []models.FeedbackEvent{}
		}
		writeJSON(w, 200, list)
	case "done":
		if r.Method != http.MethodPost {
			http.Error(w, "method", 405)
			return
		}
		var req struct {
			Note string `json:"note"`
		}
		_ = readJSON(r, &req)
		req.Note = strings.TrimSpace(req.Note)
		if len([]rune(req.Note)) > 2000 {
			writeJSON(w, 400, map[string]string{"error": "note too long"})
			return
		}
		if err := s.Store.SetFeedbackStatus(id, "done", req.Note, "admin"); err != nil {
			if err == sql.ErrNoRows {
				http.NotFound(w, r)
				return
			}
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) adminStatsVisits(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method", 405)
		return
	}
	p := parsePage(r)
	list, total, err := s.Store.ListSiteVisits(p.PageSize, p.Offset, r.URL.Query().Get("product"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if list == nil {
		list = []models.SiteVisit{}
	}
	writePage(w, p, total, list)
}

func (s *Server) adminStatsDownloads(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method", 405)
		return
	}
	p := parsePage(r)
	list, total, err := s.Store.ListDownloadEvents(p.PageSize, p.Offset, r.URL.Query().Get("product"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if list == nil {
		list = []models.DownloadEvent{}
	}
	writePage(w, p, total, list)
}

func (s *Server) adminGift(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method", 405)
		return
	}
	var req struct {
		ProductCode string `json:"product_code"`
		SkuID       string `json:"sku_id"`
		Licensee    string `json:"licensee"`
		Email       string `json:"email"`
	}
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "bad json"})
		return
	}
	sk, err := s.Store.GetSku(req.SkuID)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "sku"})
		return
	}
	o := models.Order{
		ID: db.MustID("ord"), ProductCode: req.ProductCode, SkuID: sk.ID,
		Licensee: req.Licensee, Email: req.Email, AmountCents: 0,
		Status: "pending_payment", CreatedAt: models.Now(), EmailStatus: "pending",
	}
	if err := s.Store.CreateOrder(o); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	if err := s.fulfillPaid(o.ID, "gift", "GIFT-"+o.ID, `{"gift":true}`); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"order_id": o.ID})
}

func LogPubkeys(keys license.KeyStore, products []string) {
	for _, p := range products {
		hx, err := keys.PublicHex(p)
		if err != nil {
			log.Printf("key %s: %v", p, err)
			continue
		}
		log.Printf("product %s LICENSE_PUBKEY_HEX=%s", p, hx)
	}
}

var _ = sql.ErrNoRows
