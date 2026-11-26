package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// File format matches cripta / Mojian license.json (licensee|edition|expires SHA256 then Ed25519).
type Info struct {
	Licensee string  `json:"licensee"`
	Edition  string  `json:"edition"`
	Expires  *string `json:"expires"`
	Sig      string  `json:"sig"`
}

type KeyStore struct {
	Dir string
}

func (k KeyStore) path(product string) string {
	return filepath.Join(k.Dir, product+".ed25519")
}

func (k KeyStore) Ensure(product string) (ed25519.PrivateKey, ed25519.PublicKey, error) {
	if err := os.MkdirAll(k.Dir, 0o755); err != nil {
		return nil, nil, err
	}
	p := k.path(product)
	if b, err := os.ReadFile(p); err == nil && len(b) == ed25519.PrivateKeySize {
		priv := ed25519.PrivateKey(b)
		return priv, priv.Public().(ed25519.PublicKey), nil
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(p, priv, 0o600); err != nil {
		return nil, nil, err
	}
	_ = os.WriteFile(p+".pub.hex", []byte(hex.EncodeToString(pub)), 0o644)
	return priv, pub, nil
}

func (k KeyStore) PublicHex(product string) (string, error) {
	_, pub, err := k.Ensure(product)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(pub), nil
}

func payload(licensee, edition, expires string) []byte {
	h := sha256.New()
	h.Write([]byte(licensee))
	h.Write([]byte("|"))
	h.Write([]byte(edition))
	h.Write([]byte("|"))
	h.Write([]byte(expires))
	return h.Sum(nil)
}

func Sign(priv ed25519.PrivateKey, licensee, edition, expires string) (Info, []byte, error) {
	msg := payload(licensee, edition, expires)
	sig := ed25519.Sign(priv, msg)
	var expPtr *string
	if expires != "" {
		e := expires
		expPtr = &e
	}
	info := Info{
		Licensee: licensee,
		Edition:  edition,
		Expires:  expPtr,
		Sig:      hex.EncodeToString(sig),
	}
	raw, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return Info{}, nil, err
	}
	return info, raw, nil
}

func SignProduct(keys KeyStore, product, licensee, edition, expires string) (Info, []byte, string, error) {
	priv, pub, err := keys.Ensure(product)
	if err != nil {
		return Info{}, nil, "", err
	}
	info, raw, err := Sign(priv, licensee, edition, expires)
	if err != nil {
		return Info{}, nil, "", err
	}
	return info, raw, hex.EncodeToString(pub), nil
}

func RandomToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func FormatPrice(cents int64, currency string) string {
	if currency == "" {
		currency = "CNY"
	}
	return fmt.Sprintf("%.2f %s", float64(cents)/100.0, currency)
}
