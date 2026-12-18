package services

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/1mb-dev/markgo/internal/config"
	apperrors "github.com/1mb-dev/markgo/internal/errors"
	"github.com/1mb-dev/markgo/internal/models"
)

// Ensure EmailService implements EmailServiceInterface
var _ EmailServiceInterface = (*EmailService)(nil)

// EmailService provides email functionality.
type EmailService struct {
	config    config.EmailConfig
	blogTitle string
	logger    *slog.Logger
	auth      smtp.Auth
	enabled   bool

	envelopeFrom string
	envelopeTo   string

	smtpTimeout time.Duration
}

// smtpTimeout bounds the whole SMTP conversation, dial included: two-thirds of
// the default SERVER_WRITE_TIMEOUT (15s). smtpBudget shrinks it under a shorter one.
const smtpTimeout = 10 * time.Second

// smtpBudget keeps the send inside the server's write timeout with a third left
// for the response: the send is synchronous, and a send that outlives the write
// deadline cuts the visitor's connection, so they resend and the owner gets two
// copies. A zero write timeout means none.
func smtpBudget(writeTimeout time.Duration) time.Duration {
	if writeTimeout <= 0 {
		return smtpTimeout
	}
	return min(smtpTimeout, writeTimeout*2/3)
}

// NewEmailService creates a new EmailService instance. blogTitle is the
// configured Blog.Title; it prefixes subjects so owners see their blog's
// identity, not the engine name. writeTimeout is SERVER_WRITE_TIMEOUT.
func NewEmailService(cfg *config.EmailConfig, blogTitle string, writeTimeout time.Duration, logger *slog.Logger) *EmailService {
	var auth smtp.Auth
	if cfg.Username != "" && cfg.Password != "" {
		auth = smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	}
	envelopeFrom, envelopeTo, err := cfg.Envelope()
	if err != nil && (cfg.Host != "" || cfg.Username != "" || cfg.Password != "") {
		logger.Warn("Contact form disabled: invalid email configuration", "error", err)
	}
	budget := smtpBudget(writeTimeout)
	if err == nil && budget < smtpTimeout {
		logger.Warn("SERVER_WRITE_TIMEOUT shortens the contact form's mail deadline",
			"write_timeout", writeTimeout, "smtp_deadline", budget, "default_smtp_deadline", smtpTimeout)
	}

	return &EmailService{
		config:    *cfg,
		blogTitle: blogTitle,
		logger:    logger,
		auth:      auth,
		enabled:   err == nil,

		envelopeFrom: envelopeFrom,
		envelopeTo:   envelopeTo,

		smtpTimeout: budget,
	}
}

// SendContactMessage sends a contact form message via email
func (e *EmailService) SendContactMessage(msg *models.ContactMessage) error {
	if !e.enabled {
		e.logger.Warn("Contact form disabled, skipping email send")
		return apperrors.ErrEmailNotConfigured
	}

	subject := e.contactSubject(msg.Subject)
	body, err := e.generateContactEmailBody(msg)
	if err != nil {
		return apperrors.NewHTTPError(500, "Failed to generate email template", err)
	}

	if err := e.sendEmail(subject, body); err != nil {
		return err
	}

	e.logger.Info("Contact form email sent successfully",
		"from", msg.Email,
		"name", msg.Name,
		"subject", msg.Subject)

	return nil
}

func (e *EmailService) sendEmail(subject, body string) error {
	// Build message — rejects header injection before anything is sent.
	msg, err := e.buildEmailMessage(e.config.From, e.config.To, subject, body)
	if err != nil {
		e.logger.Warn("Rejected outbound email with unsafe header value (possible injection)",
			"to", e.config.To,
			"error", err)
		return err
	}

	// EMAIL_HOST may hold a bracketed IPv6 literal; JoinHostPort adds its own brackets.
	addr := net.JoinHostPort(strings.Trim(e.config.Host, "[]"), strconv.Itoa(e.config.Port))

	e.logger.Debug("Sending email",
		"host", e.config.Host,
		"port", e.config.Port,
		"to", e.config.To,
		"subject", subject)

	// Send email
	err = sendMail(addr, e.config.Host, e.smtpTimeout, e.auth, e.envelopeFrom, e.envelopeTo, []byte(msg))
	if err != nil {
		e.logger.Error("Failed to send email",
			"error", err,
			"host", e.config.Host,
			"port", e.config.Port)
		return err
	}

	return nil
}

// errUnsafeEmailHeader is returned when a value bound for an email header
// contains CR, LF, or NUL — the bytes that enable SMTP header injection (an
// attacker-supplied "\r\nBcc: victim@x" in a contact-form field would forge
// headers and turn the operator's mail server into a relay).
var errUnsafeEmailHeader = errors.New("email header value contains CR, LF, or NUL")

// unsafeEmailHeaderValue reports whether v cannot be safely placed in an email
// header: CR/LF would split the header block (injection); NUL can truncate in
// downstream C-based parsers.
func unsafeEmailHeaderValue(v string) bool {
	return strings.ContainsAny(v, "\r\n\x00")
}

func (e *EmailService) buildEmailMessage(from, to, subject, body string) (string, error) {
	// Header-injection guard at the single chokepoint every outbound header
	// passes through, so no current or future caller can smuggle CR/LF into a
	// header value. Reject (don't silently strip) — a control char here is an
	// injection attempt, not a typo.
	for _, h := range []struct{ name, value string }{
		{"From", from}, {"To", to}, {"Subject", subject},
	} {
		if unsafeEmailHeaderValue(h.value) {
			return "", fmt.Errorf("%s header: %w", h.name, errUnsafeEmailHeader)
		}
	}

	var msg bytes.Buffer

	// Headers
	fmt.Fprintf(&msg, "From: %s\r\n", encodeAddressHeader(from))
	fmt.Fprintf(&msg, "To: %s\r\n", encodeAddressHeader(to))
	fmt.Fprintf(&msg, "Subject: %s\r\n", encodeTextHeader(subject))
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	fmt.Fprintf(&msg, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	msg.WriteString("\r\n")

	// Body
	msg.WriteString(body)

	return msg.String(), nil
}

// encodeTextHeader sends a non-ASCII value as RFC 2047 encoded words, since
// header bytes must be 7-bit. ASCII values go out exactly as given.
func encodeTextHeader(v string) string {
	if isASCII(v) {
		return v
	}
	return foldEncodedWords(mime.QEncoding.Encode("utf-8", v))
}

// encodeAddressHeader encodes a non-ASCII display name and keeps the address.
func encodeAddressHeader(v string) string {
	if isASCII(v) {
		return v
	}
	if addr, err := mail.ParseAddress(v); err == nil {
		return foldEncodedWords(addr.String())
	}
	return v
}

func isASCII(v string) bool {
	for i := 0; i < len(v); i++ {
		if v[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// foldEncodedWords puts each encoded word on its own line. The mime encoder
// joins them with a space on one line, which a long subject pushes past the
// 998-octet header limit; readers ignore the fold between encoded words.
func foldEncodedWords(v string) string {
	return strings.ReplaceAll(v, "?= =?", "?=\r\n =?")
}

func (e *EmailService) generateContactEmailBody(msg *models.ContactMessage) (string, error) {
	tmpl := `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Contact Form Submission</title>
    <style>
        body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
        .container { max-width: 600px; margin: 0 auto; padding: 20px; }
        .header { background: #f4f4f4; padding: 20px; border-radius: 5px; margin-bottom: 20px; }
        .content { background: #fff; padding: 20px; border: 1px solid #ddd; border-radius: 5px; }
        .field { margin-bottom: 15px; }
        .label { font-weight: bold; color: #555; }
        .value { margin-top: 5px; padding: 10px; background: #f9f9f9; border-radius: 3px; }
        .message { white-space: pre-wrap; }
        .footer {
            margin-top: 20px; padding: 15px; background: #f4f4f4;
            border-radius: 5px; font-size: 12px; color: #666;
        }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h2>New Contact Form Submission</h2>
            <p>Received: {{.Timestamp}}</p>
        </div>

        <div class="content">
            <div class="field">
                <div class="label">Name:</div>
                <div class="value">{{.Name}}</div>
            </div>

            <div class="field">
                <div class="label">Email:</div>
                <div class="value">{{.Email}}</div>
            </div>

            <div class="field">
                <div class="label">Subject:</div>
                <div class="value">{{.Subject}}</div>
            </div>

            <div class="field">
                <div class="label">Message:</div>
                <div class="value message">{{.Message}}</div>
            </div>
        </div>

        <div class="footer">
            <p>This message was sent from the contact form on your website</p>
            <p>Reply directly to this email to respond to {{.Name}} ({{.Email}})</p>
        </div>
    </div>
</body>
</html>`

	t, err := template.New("contact").Parse(tmpl)
	if err != nil {
		return "", err
	}

	data := struct {
		Name      string
		Email     string
		Subject   string
		Message   string
		Timestamp string
	}{
		Name:      msg.Name,
		Email:     msg.Email,
		Subject:   msg.Subject,
		Message:   msg.Message,
		Timestamp: time.Now().Format("January 2, 2006 at 3:04 PM MST"),
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// contactSubject formats a contact-form email subject with the blog title prefix.
func (e *EmailService) contactSubject(msgSubject string) string {
	return fmt.Sprintf("[%s] Contact Form: %s", e.blogTitle, msgSubject)
}

// sendMail is smtp.SendMail with one deadline over the dial and the whole
// exchange; SendMail has none, so a server that accepts and stalls blocks it forever.
func sendMail(addr, host string, timeout time.Duration, auth smtp.Auth, from, to string, msg []byte) error {
	deadline := time.Now().Add(timeout)
	conn, err := (&net.Dialer{Deadline: deadline}).Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	err = conn.SetDeadline(deadline)
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	return converse(c, host, auth, from, to, msg)
}

// converse runs SendMail's exchange: STARTTLS when offered, AUTH, one message.
func converse(c *smtp.Client, host string, auth smtp.Auth, from, to string, msg []byte) error {
	// Extension swallows the EHLO error; without this a stalled or refused EHLO
	// is reported as "server doesn't support AUTH".
	if err := c.Hello("localhost"); err != nil {
		return err
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if auth != nil {
		if ok, _ := c.Extension("AUTH"); !ok {
			return errors.New("smtp: server doesn't support AUTH")
		}
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	_, err = w.Write(msg)
	if err != nil {
		return err
	}
	err = w.Close()
	if err != nil {
		return err
	}
	// The server took the message at DATA's 250; a failed QUIT must not report it
	// unsent, or the visitor resends and the owner gets two copies.
	_ = c.Quit() //nolint:errcheck // deliberate, see above
	return nil
}
