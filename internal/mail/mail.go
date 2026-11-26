package mail

import (
	"encoding/base64"
	"fmt"
	"log"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/memo-rs/commerce-hub/internal/config"
)

type Message struct {
	To         string
	Subject    string
	BodyText   string
	AttachName string
	AttachBody []byte
}

type Mailer interface {
	Send(msg Message) error
	Driver() string
}

func New(cfg config.Config) Mailer {
	switch cfg.ResolvedMailDriver() {
	case "smtp":
		return &SMTPMailer{Cfg: cfg}
	default:
		return &LogMailer{OutDir: cfg.MailOutDir()}
	}
}

type LogMailer struct {
	OutDir string
}

func (m *LogMailer) Driver() string { return "log" }

func (m *LogMailer) Send(msg Message) error {
	_ = os.MkdirAll(m.OutDir, 0o755)
	stamp := time.Now().UTC().Format("20060102T150405")
	base := filepath.Join(m.OutDir, stamp+"_"+sanitize(msg.To))
	bodyPath := base + ".txt"
	content := fmt.Sprintf("To: %s\nSubject: %s\n\n%s\n", msg.To, msg.Subject, msg.BodyText)
	if err := os.WriteFile(bodyPath, []byte(content), 0o644); err != nil {
		return err
	}
	attachPath := ""
	if len(msg.AttachBody) > 0 {
		name := msg.AttachName
		if name == "" {
			name = "license.json"
		}
		attachPath = base + "_" + name
		if err := os.WriteFile(attachPath, msg.AttachBody, 0o644); err != nil {
			return err
		}
	}
	log.Printf("[mail:log] to=%s subject=%q body=%s attach=%s", msg.To, msg.Subject, bodyPath, attachPath)
	return nil
}

type SMTPMailer struct {
	Cfg config.Config
}

func (m *SMTPMailer) Driver() string { return "smtp" }

func (m *SMTPMailer) Send(msg Message) error {
	boundary := fmt.Sprintf("commercehub%d", time.Now().UnixNano())
	var b strings.Builder
	b.WriteString(fmt.Sprintf("From: %s\r\n", m.Cfg.SMTPFrom))
	b.WriteString(fmt.Sprintf("To: %s\r\n", msg.To))
	b.WriteString(fmt.Sprintf("Subject: %s\r\n", msg.Subject))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=%s\r\n\r\n", boundary))
	b.WriteString(fmt.Sprintf("--%s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", boundary, msg.BodyText))
	if len(msg.AttachBody) > 0 {
		name := msg.AttachName
		if name == "" {
			name = "license.json"
		}
		b.WriteString(fmt.Sprintf("--%s\r\nContent-Type: application/json; name=\"%s\"\r\n", boundary, name))
		b.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=\"%s\"\r\n", name))
		b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		enc := base64.StdEncoding.EncodeToString(msg.AttachBody)
		for i := 0; i < len(enc); i += 76 {
			j := i + 76
			if j > len(enc) {
				j = len(enc)
			}
			b.WriteString(enc[i:j])
			b.WriteString("\r\n")
		}
	}
	b.WriteString(fmt.Sprintf("--%s--\r\n", boundary))

	addr := fmt.Sprintf("%s:%d", m.Cfg.SMTPHost, m.Cfg.SMTPPort)
	var auth smtp.Auth
	if m.Cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", m.Cfg.SMTPUser, m.Cfg.SMTPPass, m.Cfg.SMTPHost)
	}
	return smtp.SendMail(addr, auth, m.Cfg.SMTPFrom, []string{msg.To}, []byte(b.String()))
}

func sanitize(s string) string {
	s = strings.ReplaceAll(s, "@", "_at_")
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, s)
	return s
}

func LicenseEmail(productName, licensee, edition, expires, downloadURL string, licenseJSON []byte) Message {
	exp := "永久"
	if expires != "" {
		exp = expires
	}
	body := fmt.Sprintf(`您好，

感谢购买 %s 商业授权。

被授权人：%s
版本：%s
有效期：%s

激活方式：打开应用 → 关于 / 设置 → 导入授权，选择本邮件附件 license.json。
也可通过链接下载：%s

（本邮件由 commerce-hub 自动发送）
`, productName, licensee, edition, exp, downloadURL)
	return Message{
		Subject:    fmt.Sprintf("[%s] 您的商业授权 license.json", productName),
		BodyText:   body,
		AttachName: "license.json",
		AttachBody: licenseJSON,
	}
}
