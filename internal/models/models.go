package models

import "time"

type Product struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Tagline   string `json:"tagline"`
	BuyBlurb  string `json:"buy_blurb"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type Sku struct {
	ID           string `json:"id"`
	ProductCode  string `json:"product_code"`
	Title        string `json:"title"`
	PriceCents   int64  `json:"price_cents"`
	Currency     string `json:"currency"`
	Edition      string `json:"edition"`
	DurationDays int    `json:"duration_days"` // 0 = perpetual
	Active       bool   `json:"active"`
}

type Release struct {
	ID          int64  `json:"id"`
	ProductCode string `json:"product_code"`
	OS          string `json:"os"`
	Version     string `json:"version"`
	Channel     string `json:"channel"`
	FilePath    string `json:"-"`
	Filename    string `json:"filename"`
	SHA256      string `json:"sha256"`
	Changelog   string `json:"changelog"`
	IsLatest    bool   `json:"is_latest"`
	PublishedAt string `json:"published_at"`
}

type Feedback struct {
	ID         int64  `json:"id"`
	Product    string `json:"product"`
	Kind       string `json:"kind"`
	OS         string `json:"os"`
	Contact    string `json:"contact"`
	Body       string `json:"body"`
	AppVersion string `json:"app_version"`
	Status     string `json:"status"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at,omitempty"`
}

// FeedbackEvent is an append-only audit record for feedback processing.
type FeedbackEvent struct {
	ID         int64  `json:"id"`
	FeedbackID int64  `json:"feedback_id"`
	Action     string `json:"action"` // created | status_changed
	FromStatus string `json:"from_status"`
	ToStatus   string `json:"to_status"`
	Note       string `json:"note"`
	Actor      string `json:"actor"` // public | admin
	CreatedAt  string `json:"created_at"`
}

// SiteVisit records a public page view.
type SiteVisit struct {
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	Product   string `json:"product"`
	IP        string `json:"ip"`
	UserAgent string `json:"user_agent"`
	CreatedAt string `json:"created_at"`
}

// DownloadEvent records a product package download.
type DownloadEvent struct {
	ID         int64  `json:"id"`
	Product    string `json:"product"`
	OS         string `json:"os"`
	Version    string `json:"version"`
	Filename   string `json:"filename"`
	IP         string `json:"ip"`
	UserAgent  string `json:"user_agent"`
	CreatedAt  string `json:"created_at"`
}

type Order struct {
	ID            string  `json:"id"`
	ProductCode   string  `json:"product_code"`
	SkuID         string  `json:"sku_id"`
	Licensee      string  `json:"licensee"`
	Email         string  `json:"email"`
	AmountCents   int64   `json:"amount_cents"`
	Status        string  `json:"status"`
	CreatedAt     string  `json:"created_at"`
	PaidAt        *string `json:"paid_at,omitempty"`
	FulfillError  string  `json:"fulfill_error,omitempty"`
	EmailStatus   string  `json:"email_status"`
	EmailSentAt   *string `json:"email_sent_at,omitempty"`
	EmailError    string  `json:"email_error,omitempty"`
	EmailAttempts int     `json:"email_attempts"`
}

type Payment struct {
	ID              string `json:"id"`
	OrderID         string `json:"order_id"`
	Provider        string `json:"provider"`
	ProviderTradeNo string `json:"provider_trade_no"`
	Status          string `json:"status"`
	RawNotify       string `json:"raw_notify,omitempty"`
	CreatedAt       string `json:"created_at"`
}

type License struct {
	ID            string  `json:"id"`
	OrderID       string  `json:"order_id"`
	ProductCode   string  `json:"product_code"`
	Licensee      string  `json:"licensee"`
	Edition       string  `json:"edition"`
	Expires       string  `json:"expires"` // empty = perpetual; else RFC3339
	Sig           string  `json:"sig"`
	DownloadToken string  `json:"download_token"`
	Status        string  `json:"status"`
	CreatedAt     string  `json:"created_at"`
	JSONBody      string  `json:"-"` // raw license.json
}

func Now() string {
	return time.Now().UTC().Format(time.RFC3339)
}
