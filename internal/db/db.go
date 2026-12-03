package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/memo-rs/commerce-hub/internal/models"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

type Store struct {
	DB *sql.DB
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{DB: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS products (
  code TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  tagline TEXT NOT NULL DEFAULT '',
  buy_blurb TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS skus (
  id TEXT PRIMARY KEY,
  product_code TEXT NOT NULL REFERENCES products(code),
  title TEXT NOT NULL,
  price_cents INTEGER NOT NULL,
  currency TEXT NOT NULL DEFAULT 'CNY',
  edition TEXT NOT NULL DEFAULT '商业版',
  duration_days INTEGER NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS releases (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_code TEXT NOT NULL REFERENCES products(code),
  os TEXT NOT NULL DEFAULT 'windows',
  version TEXT NOT NULL,
  channel TEXT NOT NULL DEFAULT 'stable',
  file_path TEXT NOT NULL DEFAULT '',
  filename TEXT NOT NULL DEFAULT '',
  sha256 TEXT NOT NULL DEFAULT '',
  changelog TEXT NOT NULL DEFAULT '',
  is_latest INTEGER NOT NULL DEFAULT 0,
  published_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS feedback (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product TEXT NOT NULL,
  kind TEXT NOT NULL DEFAULT '',
  os TEXT NOT NULL DEFAULT '',
  contact TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL,
  app_version TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'new',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS feedback_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  feedback_id INTEGER NOT NULL,
  action TEXT NOT NULL,
  from_status TEXT NOT NULL DEFAULT '',
  to_status TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  actor TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_feedback_events_fid ON feedback_events(feedback_id, id);
CREATE TABLE IF NOT EXISTS orders (
  id TEXT PRIMARY KEY,
  product_code TEXT NOT NULL,
  sku_id TEXT NOT NULL,
  licensee TEXT NOT NULL,
  email TEXT NOT NULL,
  amount_cents INTEGER NOT NULL,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL,
  paid_at TEXT,
  fulfill_error TEXT NOT NULL DEFAULT '',
  email_status TEXT NOT NULL DEFAULT 'pending',
  email_sent_at TEXT,
  email_error TEXT NOT NULL DEFAULT '',
  email_attempts INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS payments (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL REFERENCES orders(id),
  provider TEXT NOT NULL,
  provider_trade_no TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  raw_notify TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS licenses (
  id TEXT PRIMARY KEY,
  order_id TEXT NOT NULL DEFAULT '',
  product_code TEXT NOT NULL,
  licensee TEXT NOT NULL,
  edition TEXT NOT NULL,
  expires TEXT NOT NULL DEFAULT '',
  sig TEXT NOT NULL,
  download_token TEXT NOT NULL UNIQUE,
  status TEXT NOT NULL DEFAULT 'active',
  created_at TEXT NOT NULL,
  json_body TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS admins (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  password_hash TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS site_visits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  path TEXT NOT NULL DEFAULT '',
  product TEXT NOT NULL DEFAULT '',
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_site_visits_created ON site_visits(created_at DESC, id DESC);
CREATE TABLE IF NOT EXISTS download_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product TEXT NOT NULL DEFAULT '',
  os TEXT NOT NULL DEFAULT '',
  version TEXT NOT NULL DEFAULT '',
  filename TEXT NOT NULL DEFAULT '',
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_download_events_created ON download_events(created_at DESC, id DESC);
`
	if _, err := s.DB.Exec(schema); err != nil {
		return err
	}
	if err := s.ensureReleaseColumns(); err != nil {
		return err
	}
	if err := s.ensureFeedbackColumns(); err != nil {
		return err
	}
	return s.ensureStatsTables()
}

func (s *Store) ensureStatsTables() error {
	if _, err := s.DB.Exec(`
CREATE TABLE IF NOT EXISTS site_visits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  path TEXT NOT NULL DEFAULT '',
  product TEXT NOT NULL DEFAULT '',
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
)`); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_site_visits_created ON site_visits(created_at DESC, id DESC)`); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`
CREATE TABLE IF NOT EXISTS download_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product TEXT NOT NULL DEFAULT '',
  os TEXT NOT NULL DEFAULT '',
  version TEXT NOT NULL DEFAULT '',
  filename TEXT NOT NULL DEFAULT '',
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
)`); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_download_events_created ON download_events(created_at DESC, id DESC)`); err != nil {
		return err
	}
	return nil
}

func (s *Store) ensureFeedbackColumns() error {
	cols, err := s.tableColumns("feedback")
	if err != nil {
		return err
	}
	if !cols["kind"] {
		if _, err := s.DB.Exec(`ALTER TABLE feedback ADD COLUMN kind TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if !cols["app_version"] {
		if _, err := s.DB.Exec(`ALTER TABLE feedback ADD COLUMN app_version TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if !cols["updated_at"] {
		if _, err := s.DB.Exec(`ALTER TABLE feedback ADD COLUMN updated_at TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	if _, err := s.DB.Exec(`
CREATE TABLE IF NOT EXISTS feedback_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  feedback_id INTEGER NOT NULL,
  action TEXT NOT NULL,
  from_status TEXT NOT NULL DEFAULT '',
  to_status TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  actor TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
)`); err != nil {
		return err
	}
	if _, err := s.DB.Exec(`CREATE INDEX IF NOT EXISTS idx_feedback_events_fid ON feedback_events(feedback_id, id)`); err != nil {
		return err
	}
	return nil
}

func (s *Store) ensureReleaseColumns() error {
	cols, err := s.tableColumns("releases")
	if err != nil {
		return err
	}
	if !cols["os"] {
		if _, err := s.DB.Exec(`ALTER TABLE releases ADD COLUMN os TEXT NOT NULL DEFAULT 'windows'`); err != nil {
			return err
		}
	}
	if !cols["filename"] {
		if _, err := s.DB.Exec(`ALTER TABLE releases ADD COLUMN filename TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	_, err = s.DB.Exec(`UPDATE releases SET os='windows' WHERE os IS NULL OR os=''`)
	return err
}

func (s *Store) tableColumns(table string) (map[string]bool, error) {
	rows, err := s.DB.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func (s *Store) EnsureAdmin(password string) error {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(1) FROM admins`).Scan(&n)
	if n > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`INSERT INTO admins(id, password_hash) VALUES(1, ?)`, string(hash))
	return err
}

func (s *Store) CheckAdmin(password string) bool {
	var hash string
	if err := s.DB.QueryRow(`SELECT password_hash FROM admins WHERE id=1`).Scan(&hash); err != nil {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *Store) SeedProducts() error {
	now := models.Now()
	products := []models.Product{
		{Code: "memo", Name: "密笺（cripta）", Tagline: "本地加密 · 可同步 · 可换机", BuyBlurb: "标准版本机功能完整可用；商业许可启用局域网发现与同步。"},
		{Code: "lumen", Name: "墨见（Mojian）", Tagline: "本地所见即所得 Markdown", BuyBlurb: "本版含编辑、公式、流程图、PDF/Word 导出与自备密钥的 AI；商业许可为记名凭证及后续增值权益资格。"},
		{Code: "ime", Name: "YC 输入法", Tagline: "跨平台输入法", BuyBlurb: "本版能力以安装包为准；商业许可为记名凭证及后续增值权益资格。"},
	}
	for _, p := range products {
		if _, err := s.DB.Exec(`
INSERT INTO products(code,name,tagline,buy_blurb,updated_at) VALUES(?,?,?,?,?)
ON CONFLICT(code) DO UPDATE SET
  name=excluded.name,
  tagline=excluded.tagline,
  buy_blurb=excluded.buy_blurb,
  updated_at=excluded.updated_at`, p.Code, p.Name, p.Tagline, p.BuyBlurb, now); err != nil {
			return err
		}
	}
	skus := []models.Sku{
		{ID: "memo-pro-perm", ProductCode: "memo", Title: "商业版 · 永久", PriceCents: 9900, Currency: "CNY", Edition: "商业版", DurationDays: 0, Active: true},
		{ID: "lumen-pro-perm", ProductCode: "lumen", Title: "商业版 · 永久", PriceCents: 12900, Currency: "CNY", Edition: "商业版", DurationDays: 0, Active: true},
		{ID: "ime-pro-perm", ProductCode: "ime", Title: "商业版 · 永久", PriceCents: 19900, Currency: "CNY", Edition: "商业版", DurationDays: 0, Active: true},
	}
	for _, sk := range skus {
		active := 0
		if sk.Active {
			active = 1
		}
		if _, err := s.DB.Exec(`
INSERT INTO skus(id,product_code,title,price_cents,currency,edition,duration_days,active)
VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`,
			sk.ID, sk.ProductCode, sk.Title, sk.PriceCents, sk.Currency, sk.Edition, sk.DurationDays, active); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetProduct(code string) (*models.Product, error) {
	var p models.Product
	err := s.DB.QueryRow(`SELECT code,name,tagline,buy_blurb,updated_at FROM products WHERE code=?`, code).
		Scan(&p.Code, &p.Name, &p.Tagline, &p.BuyBlurb, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) ListProducts() ([]models.Product, error) {
	rows, err := s.DB.Query(`SELECT code,name,tagline,buy_blurb,updated_at FROM products ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Product
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(&p.Code, &p.Name, &p.Tagline, &p.BuyBlurb, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) UpdateProduct(p models.Product) error {
	_, err := s.DB.Exec(`UPDATE products SET name=?, tagline=?, buy_blurb=?, updated_at=? WHERE code=?`,
		p.Name, p.Tagline, p.BuyBlurb, models.Now(), p.Code)
	return err
}

func (s *Store) ListSkus(product string, activeOnly bool) ([]models.Sku, error) {
	q := `SELECT id,product_code,title,price_cents,currency,edition,duration_days,active FROM skus WHERE product_code=?`
	if activeOnly {
		q += ` AND active=1`
	}
	q += ` ORDER BY price_cents`
	rows, err := s.DB.Query(q, product)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Sku
	for rows.Next() {
		var sk models.Sku
		var active int
		if err := rows.Scan(&sk.ID, &sk.ProductCode, &sk.Title, &sk.PriceCents, &sk.Currency, &sk.Edition, &sk.DurationDays, &active); err != nil {
			return nil, err
		}
		sk.Active = active == 1
		out = append(out, sk)
	}
	return out, nil
}

func (s *Store) GetSku(id string) (*models.Sku, error) {
	var sk models.Sku
	var active int
	err := s.DB.QueryRow(`SELECT id,product_code,title,price_cents,currency,edition,duration_days,active FROM skus WHERE id=?`, id).
		Scan(&sk.ID, &sk.ProductCode, &sk.Title, &sk.PriceCents, &sk.Currency, &sk.Edition, &sk.DurationDays, &active)
	if err != nil {
		return nil, err
	}
	sk.Active = active == 1
	return &sk, nil
}

func (s *Store) CreateOrder(o models.Order) error {
	_, err := s.DB.Exec(`
INSERT INTO orders(id,product_code,sku_id,licensee,email,amount_cents,status,created_at,email_status)
VALUES(?,?,?,?,?,?,?,?,?)`,
		o.ID, o.ProductCode, o.SkuID, o.Licensee, o.Email, o.AmountCents, o.Status, o.CreatedAt, o.EmailStatus)
	return err
}

func (s *Store) GetOrder(id string) (*models.Order, error) {
	var o models.Order
	var paid, sent sql.NullString
	err := s.DB.QueryRow(`
SELECT id,product_code,sku_id,licensee,email,amount_cents,status,created_at,paid_at,fulfill_error,
 email_status,email_sent_at,email_error,email_attempts FROM orders WHERE id=?`, id).
		Scan(&o.ID, &o.ProductCode, &o.SkuID, &o.Licensee, &o.Email, &o.AmountCents, &o.Status, &o.CreatedAt,
			&paid, &o.FulfillError, &o.EmailStatus, &sent, &o.EmailError, &o.EmailAttempts)
	if err != nil {
		return nil, err
	}
	if paid.Valid {
		o.PaidAt = &paid.String
	}
	if sent.Valid {
		o.EmailSentAt = &sent.String
	}
	return &o, nil
}

func (s *Store) ListOrders(limit, offset int) ([]models.Order, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM orders`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.Query(`
SELECT id,product_code,sku_id,licensee,email,amount_cents,status,created_at,paid_at,fulfill_error,
 email_status,email_sent_at,email_error,email_attempts FROM orders ORDER BY created_at DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.Order
	for rows.Next() {
		var o models.Order
		var paid, sent sql.NullString
		if err := rows.Scan(&o.ID, &o.ProductCode, &o.SkuID, &o.Licensee, &o.Email, &o.AmountCents, &o.Status, &o.CreatedAt,
			&paid, &o.FulfillError, &o.EmailStatus, &sent, &o.EmailError, &o.EmailAttempts); err != nil {
			return nil, 0, err
		}
		if paid.Valid {
			o.PaidAt = &paid.String
		}
		if sent.Valid {
			o.EmailSentAt = &sent.String
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}

func (s *Store) UpdateOrderStatus(id, status string, paidAt *string) error {
	_, err := s.DB.Exec(`UPDATE orders SET status=?, paid_at=COALESCE(?, paid_at) WHERE id=?`, status, paidAt, id)
	return err
}

func (s *Store) SetOrderFulfilled(id string) error {
	_, err := s.DB.Exec(`UPDATE orders SET status='fulfilled', fulfill_error='' WHERE id=?`, id)
	return err
}

func (s *Store) SetOrderFulfillError(id, msg string) error {
	_, err := s.DB.Exec(`UPDATE orders SET fulfill_error=? WHERE id=?`, msg, id)
	return err
}

func (s *Store) SetOrderEmail(id, status, errMsg string) error {
	now := models.Now()
	_, err := s.DB.Exec(`
UPDATE orders SET email_status=?, email_error=?, email_attempts=email_attempts+1,
 email_sent_at=CASE WHEN ?= 'sent' THEN ? ELSE email_sent_at END WHERE id=?`,
		status, errMsg, status, now, id)
	return err
}

func (s *Store) CreatePayment(p models.Payment) error {
	_, err := s.DB.Exec(`
INSERT INTO payments(id,order_id,provider,provider_trade_no,status,raw_notify,created_at)
VALUES(?,?,?,?,?,?,?)`, p.ID, p.OrderID, p.Provider, p.ProviderTradeNo, p.Status, p.RawNotify, p.CreatedAt)
	return err
}

func (s *Store) HasPaidPayment(orderID string) bool {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(1) FROM payments WHERE order_id=? AND status='paid'`, orderID).Scan(&n)
	return n > 0
}

func (s *Store) CreateLicense(l models.License) error {
	_, err := s.DB.Exec(`
INSERT INTO licenses(id,order_id,product_code,licensee,edition,expires,sig,download_token,status,created_at,json_body)
VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		l.ID, l.OrderID, l.ProductCode, l.Licensee, l.Edition, l.Expires, l.Sig, l.DownloadToken, l.Status, l.CreatedAt, l.JSONBody)
	return err
}

func (s *Store) LicenseByOrder(orderID string) (*models.License, error) {
	var l models.License
	err := s.DB.QueryRow(`
SELECT id,order_id,product_code,licensee,edition,expires,sig,download_token,status,created_at,json_body
FROM licenses WHERE order_id=? ORDER BY created_at DESC LIMIT 1`, orderID).
		Scan(&l.ID, &l.OrderID, &l.ProductCode, &l.Licensee, &l.Edition, &l.Expires, &l.Sig, &l.DownloadToken, &l.Status, &l.CreatedAt, &l.JSONBody)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) LicenseByToken(token string) (*models.License, error) {
	var l models.License
	err := s.DB.QueryRow(`
SELECT id,order_id,product_code,licensee,edition,expires,sig,download_token,status,created_at,json_body
FROM licenses WHERE download_token=?`, token).
		Scan(&l.ID, &l.OrderID, &l.ProductCode, &l.Licensee, &l.Edition, &l.Expires, &l.Sig, &l.DownloadToken, &l.Status, &l.CreatedAt, &l.JSONBody)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) ListLicenses(limit, offset int) ([]models.License, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM licenses`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.Query(`
SELECT id,order_id,product_code,licensee,edition,expires,sig,download_token,status,created_at,json_body
FROM licenses ORDER BY created_at DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.License
	for rows.Next() {
		var l models.License
		if err := rows.Scan(&l.ID, &l.OrderID, &l.ProductCode, &l.Licensee, &l.Edition, &l.Expires, &l.Sig, &l.DownloadToken, &l.Status, &l.CreatedAt, &l.JSONBody); err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

func (s *Store) RevokeLicense(id string) error {
	_, err := s.DB.Exec(`UPDATE licenses SET status='revoked' WHERE id=?`, id)
	return err
}

func scanRelease(scanner interface{ Scan(dest ...any) error }) (models.Release, error) {
	var r models.Release
	var latest int
	err := scanner.Scan(
		&r.ID, &r.ProductCode, &r.OS, &r.Version, &r.Channel,
		&r.FilePath, &r.Filename, &r.SHA256, &r.Changelog, &latest, &r.PublishedAt,
	)
	if err != nil {
		return r, err
	}
	r.IsLatest = latest == 1
	if r.OS == "" {
		r.OS = "windows"
	}
	if r.Filename == "" && r.FilePath != "" {
		r.Filename = filepath.Base(r.FilePath)
	}
	return r, nil
}

func (s *Store) CreateRelease(r models.Release) (int64, error) {
	if r.OS == "" {
		r.OS = "windows"
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if r.IsLatest {
		if _, err := tx.Exec(`UPDATE releases SET is_latest=0 WHERE product_code=? AND os=?`, r.ProductCode, r.OS); err != nil {
			return 0, err
		}
	}
	latest := 0
	if r.IsLatest {
		latest = 1
	}
	res, err := tx.Exec(`
INSERT INTO releases(product_code,os,version,channel,file_path,filename,sha256,changelog,is_latest,published_at)
VALUES(?,?,?,?,?,?,?,?,?,?)`,
		r.ProductCode, r.OS, r.Version, r.Channel, r.FilePath, r.Filename, r.SHA256, r.Changelog, latest, r.PublishedAt)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, tx.Commit()
}

func (s *Store) GetRelease(id int64) (*models.Release, error) {
	r, err := scanRelease(s.DB.QueryRow(`
SELECT id,product_code,os,version,channel,file_path,filename,sha256,changelog,is_latest,published_at
FROM releases WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) DeleteRelease(id int64) (*models.Release, error) {
	rel, err := s.GetRelease(id)
	if err != nil {
		return nil, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM releases WHERE id=?`, id); err != nil {
		return nil, err
	}
	if rel.IsLatest {
		var nextID sql.NullInt64
		err := tx.QueryRow(`
SELECT id FROM releases
WHERE product_code=? AND os=? AND file_path!=''
ORDER BY published_at DESC, id DESC LIMIT 1`, rel.ProductCode, rel.OS).Scan(&nextID)
		if err == nil && nextID.Valid {
			if _, err := tx.Exec(`UPDATE releases SET is_latest=1 WHERE id=?`, nextID.Int64); err != nil {
				return nil, err
			}
		} else if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return rel, nil
}

func (s *Store) LatestRelease(product string) (*models.Release, error) {
	return s.LatestReleaseForOS(product, "")
}

func (s *Store) LatestReleaseForOS(product, osName string) (*models.Release, error) {
	prefer := []string{"windows", "macos", "linux"}
	if osName != "" {
		prefer = []string{osName}
	}
	for _, osKey := range prefer {
		r, err := s.latestReleaseExact(product, osKey)
		if err == nil {
			return r, nil
		}
		if err != sql.ErrNoRows {
			return nil, err
		}
	}
	if osName != "" {
		return nil, sql.ErrNoRows
	}
	r, err := scanRelease(s.DB.QueryRow(`
SELECT id,product_code,os,version,channel,file_path,filename,sha256,changelog,is_latest,published_at
FROM releases WHERE product_code=? AND file_path!='' ORDER BY published_at DESC, id DESC LIMIT 1`, product))
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) latestReleaseExact(product, osName string) (*models.Release, error) {
	r, err := scanRelease(s.DB.QueryRow(`
SELECT id,product_code,os,version,channel,file_path,filename,sha256,changelog,is_latest,published_at
FROM releases
WHERE product_code=? AND os=? AND is_latest=1 AND file_path!=''
ORDER BY published_at DESC, id DESC LIMIT 1`, product, osName))
	if err == nil {
		return &r, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}
	r, err = scanRelease(s.DB.QueryRow(`
SELECT id,product_code,os,version,channel,file_path,filename,sha256,changelog,is_latest,published_at
FROM releases
WHERE product_code=? AND os=? AND file_path!=''
ORDER BY published_at DESC, id DESC LIMIT 1`, product, osName))
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) ListLatestByOS(product string) ([]models.Release, error) {
	var out []models.Release
	for _, osKey := range []string{"windows", "macos", "linux"} {
		r, err := s.LatestReleaseForOS(product, osKey)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, nil
}

func (s *Store) ListReleases(product string) ([]models.Release, error) {
	rows, err := s.DB.Query(`
SELECT id,product_code,os,version,channel,file_path,filename,sha256,changelog,is_latest,published_at
FROM releases WHERE product_code=? ORDER BY published_at DESC, id DESC`, product)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Release
	for rows.Next() {
		r, err := scanRelease(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) CreateFeedback(f models.Feedback) (int64, error) {
	if f.Status == "" {
		f.Status = "new"
	}
	if f.CreatedAt == "" {
		f.CreatedAt = models.Now()
	}
	if f.UpdatedAt == "" {
		f.UpdatedAt = f.CreatedAt
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`
INSERT INTO feedback(product,kind,os,contact,body,app_version,status,created_at,updated_at)
VALUES(?,?,?,?,?,?,?,?,?)`,
		f.Product, f.Kind, f.OS, f.Contact, f.Body, f.AppVersion, f.Status, f.CreatedAt, f.UpdatedAt)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`
INSERT INTO feedback_events(feedback_id,action,from_status,to_status,note,actor,created_at)
VALUES(?,?,?,?,?,?,?)`,
		id, "created", "", f.Status, "", "public", f.CreatedAt); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) ListFeedback(limit, offset int, product string) ([]models.Feedback, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	product = strings.ToLower(strings.TrimSpace(product))
	var (
		total int
		rows  *sql.Rows
		err   error
	)
	if product == "" || product == "all" {
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM feedback`).Scan(&total); err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.Query(`
SELECT id,product,kind,os,contact,body,app_version,status,created_at,COALESCE(updated_at,'')
FROM feedback ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, limit, offset)
	} else {
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM feedback WHERE product=?`, product).Scan(&total); err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.Query(`
SELECT id,product,kind,os,contact,body,app_version,status,created_at,COALESCE(updated_at,'')
FROM feedback WHERE product=? ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, product, limit, offset)
	}
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.Feedback
	for rows.Next() {
		var f models.Feedback
		if err := rows.Scan(
			&f.ID, &f.Product, &f.Kind, &f.OS, &f.Contact, &f.Body, &f.AppVersion, &f.Status, &f.CreatedAt, &f.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		out = append(out, f)
	}
	return out, total, rows.Err()
}

func (s *Store) SetFeedbackStatus(id int64, status, note, actor string) error {
	status = strings.TrimSpace(status)
	note = strings.TrimSpace(note)
	actor = strings.TrimSpace(actor)
	if status == "" {
		return fmt.Errorf("status required")
	}
	if actor == "" {
		actor = "admin"
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var from string
	err = tx.QueryRow(`SELECT status FROM feedback WHERE id=?`, id).Scan(&from)
	if err != nil {
		return err
	}
	if from == status {
		return nil
	}
	now := models.Now()
	res, err := tx.Exec(`UPDATE feedback SET status=?, updated_at=? WHERE id=?`, status, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.Exec(`
INSERT INTO feedback_events(feedback_id,action,from_status,to_status,note,actor,created_at)
VALUES(?,?,?,?,?,?,?)`,
		id, "status_changed", from, status, note, actor, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ListFeedbackEvents(feedbackID int64) ([]models.FeedbackEvent, error) {
	rows, err := s.DB.Query(`
SELECT id,feedback_id,action,from_status,to_status,note,actor,created_at
FROM feedback_events WHERE feedback_id=? ORDER BY id ASC`, feedbackID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.FeedbackEvent
	for rows.Next() {
		var e models.FeedbackEvent
		if err := rows.Scan(
			&e.ID, &e.FeedbackID, &e.Action, &e.FromStatus, &e.ToStatus, &e.Note, &e.Actor, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateSiteVisit(v models.SiteVisit) (int64, error) {
	if v.CreatedAt == "" {
		v.CreatedAt = models.Now()
	}
	res, err := s.DB.Exec(`
INSERT INTO site_visits(path,product,ip,user_agent,created_at)
VALUES(?,?,?,?,?)`, v.Path, v.Product, v.IP, v.UserAgent, v.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListSiteVisits(limit, offset int, product string) ([]models.SiteVisit, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	product = strings.ToLower(strings.TrimSpace(product))
	var (
		total int
		rows  *sql.Rows
		err   error
	)
	if product == "" || product == "all" {
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM site_visits`).Scan(&total); err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.Query(`
SELECT id,path,product,ip,user_agent,created_at
FROM site_visits ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, limit, offset)
	} else {
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM site_visits WHERE product=?`, product).Scan(&total); err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.Query(`
SELECT id,path,product,ip,user_agent,created_at
FROM site_visits WHERE product=? ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, product, limit, offset)
	}
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.SiteVisit
	for rows.Next() {
		var v models.SiteVisit
		if err := rows.Scan(&v.ID, &v.Path, &v.Product, &v.IP, &v.UserAgent, &v.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}

func (s *Store) CreateDownloadEvent(e models.DownloadEvent) (int64, error) {
	if e.CreatedAt == "" {
		e.CreatedAt = models.Now()
	}
	res, err := s.DB.Exec(`
INSERT INTO download_events(product,os,version,filename,ip,user_agent,created_at)
VALUES(?,?,?,?,?,?,?)`, e.Product, e.OS, e.Version, e.Filename, e.IP, e.UserAgent, e.CreatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListDownloadEvents(limit, offset int, product string) ([]models.DownloadEvent, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	product = strings.ToLower(strings.TrimSpace(product))
	var (
		total int
		rows  *sql.Rows
		err   error
	)
	if product == "" || product == "all" {
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM download_events`).Scan(&total); err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.Query(`
SELECT id,product,os,version,filename,ip,user_agent,created_at
FROM download_events ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, limit, offset)
	} else {
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM download_events WHERE product=?`, product).Scan(&total); err != nil {
			return nil, 0, err
		}
		rows, err = s.DB.Query(`
SELECT id,product,os,version,filename,ip,user_agent,created_at
FROM download_events WHERE product=? ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, product, limit, offset)
	}
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []models.DownloadEvent
	for rows.Next() {
		var e models.DownloadEvent
		if err := rows.Scan(&e.ID, &e.Product, &e.OS, &e.Version, &e.Filename, &e.IP, &e.UserAgent, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

func ExpiresFromDuration(days int) string {
	if days <= 0 {
		return ""
	}
	return time.Now().UTC().AddDate(0, 0, days).Format(time.RFC3339)
}

func MustID(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}
