package services

import (
	"bytes"
	"errors"
	"log/slog"
	"mime"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/1mb-dev/markgo/internal/config"
	apperrors "github.com/1mb-dev/markgo/internal/errors"
	"github.com/1mb-dev/markgo/internal/models"
)

const testBlogTitle = "TestBlog"

func newTestEmailService(cfg *config.EmailConfig) *EmailService {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	return NewEmailService(cfg, testBlogTitle, 0, logger)
}

func TestNewEmailService(t *testing.T) {
	tests := []struct {
		name    string
		config  config.EmailConfig
		hasAuth bool
	}{
		{"with credentials", config.EmailConfig{Host: "smtp.gmail.com", Port: 587, Username: "u", Password: "p", From: "a@b.com", To: "c@d.com"}, true},
		{"without credentials", config.EmailConfig{Host: "smtp.gmail.com", Port: 587, From: "a@b.com", To: "c@d.com"}, false},
		{"empty config", config.EmailConfig{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := newTestEmailService(&tt.config)
			assert.NotNil(t, service)
			if tt.hasAuth {
				assert.NotNil(t, service.auth)
			} else {
				assert.Nil(t, service.auth)
			}
		})
	}
}

// A 465 server expects TLS before the greeting while net/smtp waits for the
// 220, so every send stalls to smtpTimeout: 465 must hide the form, not only warn.
func TestNewEmailService_ImplicitTLSPortDisablesContact(t *testing.T) {
	creds := config.EmailConfig{Host: "smtp.example.com", Username: "u", Password: "p", From: "a@example.com", To: "b@example.com"}
	tests := []struct {
		port    int
		enabled bool
	}{
		{465, false},
		{587, true},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.port), func(t *testing.T) {
			var buf bytes.Buffer
			cfg := creds
			cfg.Port = tt.port
			svc := NewEmailService(&cfg, testBlogTitle, 0, slog.New(slog.NewTextHandler(&buf, nil)))

			assert.Equal(t, tt.enabled, cfg.Enabled())
			assert.Equal(t, tt.enabled, svc.enabled)
			if tt.enabled {
				assert.Empty(t, buf.String())
				return
			}
			assert.Equal(t, 1, strings.Count(buf.String(), "level=WARN"), buf.String())
			assert.Contains(t, buf.String(), "Contact form disabled: invalid email configuration")
			assert.Contains(t, buf.String(), "Email port 465 (implicit TLS) is not supported; use 587 (STARTTLS)")
		})
	}
}

// EMAIL_HOST, EMAIL_USERNAME and EMAIL_PASSWORD default empty, so any of them
// set means the operator meant to enable mail. EMAIL_FROM and EMAIL_TO have
// defaults and say nothing.
func TestNewEmailService_WarnsOnPartialSetup(t *testing.T) {
	defaults := config.EmailConfig{Port: 587, From: "noreply@yourdomain.com", To: "me@example.com"}
	tests := []struct {
		name   string
		mutate func(*config.EmailConfig)
		warn   bool
	}{
		{"defaults", func(*config.EmailConfig) {}, false},
		{"host only", func(c *config.EmailConfig) { c.Host = "smtp.example.com" }, true},
		{"username only", func(c *config.EmailConfig) { c.Username = "u" }, true},
		{"password only", func(c *config.EmailConfig) { c.Password = "p" }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			cfg := defaults
			tt.mutate(&cfg)
			NewEmailService(&cfg, testBlogTitle, 0, slog.New(slog.NewTextHandler(&buf, nil)))
			if tt.warn {
				assert.Contains(t, buf.String(), "Contact form disabled: invalid email configuration")
			} else {
				assert.Empty(t, buf.String())
			}
		})
	}
}

func TestNewEmailService_InvalidConfigDisablesContact(t *testing.T) {
	var buf bytes.Buffer
	cfg := config.EmailConfig{Host: "127.0.0.1", Port: 1, Username: "u", Password: "p", From: "not-an-email", To: "b@example.com"}
	svc := NewEmailService(&cfg, testBlogTitle, 0, slog.New(slog.NewTextHandler(&buf, nil)))

	assert.Contains(t, buf.String(), "Contact form disabled")
	err := svc.SendContactMessage(&models.ContactMessage{Name: "A", Email: "a@example.com", Subject: "Hi", Message: "Hello"})
	assert.ErrorIs(t, err, apperrors.ErrEmailNotConfigured)
	assert.Contains(t, buf.String(), "Contact form disabled, skipping email send")
}

func TestEmailService_SendContactMessage_NoCredentials(t *testing.T) {
	configs := []config.EmailConfig{
		{Host: "smtp.example.com", Port: 587, From: "a@b.com", To: "c@d.com"},
		{Host: "smtp.example.com", Port: 587, Username: "", Password: "", From: "a@b.com", To: "c@d.com"},
	}

	msg := &models.ContactMessage{Name: "John", Email: "john@example.com", Subject: "Test", Message: "Hello"}
	for _, cfg := range configs {
		service := newTestEmailService(&cfg)
		err := service.SendContactMessage(msg)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "email not configured")
	}
}

func TestEmailService_BuildEmailMessage(t *testing.T) {
	service := newTestEmailService(&config.EmailConfig{})
	msg, err := service.buildEmailMessage("from@a.com", "to@b.com", "Subject", "<p>Body</p>")
	assert.NoError(t, err)

	assert.Contains(t, msg, "From: from@a.com")
	assert.Contains(t, msg, "To: to@b.com")
	assert.Contains(t, msg, "Subject: Subject")
	assert.Contains(t, msg, "MIME-Version: 1.0")
	assert.Contains(t, msg, "Content-Type: text/html; charset=UTF-8")
	assert.Contains(t, msg, "<p>Body</p>")
	assert.Contains(t, msg, "\r\n")
}

// TestEmailService_BuildEmailMessage_RejectsHeaderInjection pins the v3.21.1
// fix: a CR/LF/NUL in any header value (notably an attacker-supplied contact
// Subject) is rejected at the buildEmailMessage chokepoint, so the SMTP message
// can never carry a forged header. Reject, don't strip — the email isn't sent.
func TestEmailService_BuildEmailMessage_RejectsHeaderInjection(t *testing.T) {
	service := newTestEmailService(&config.EmailConfig{})

	const safe = "ok@a.com"
	cases := []struct {
		name, from, to, subject string
	}{
		{"CRLF in subject (Bcc injection)", safe, safe, "Hi\r\nBcc: victim@evil.com"},
		{"bare LF in subject", safe, safe, "Hi\nBcc: victim@evil.com"},
		{"bare CR in subject", safe, safe, "Hi\rX-Inject: 1"},
		{"NUL in subject", safe, safe, "Hi\x00truncate"},
		{"CRLF in To", safe, "ok@a.com\r\nCc: victim@evil.com", "Subject"},
		{"CRLF in From", "ok@a.com\r\nReturn-Path: x", safe, "Subject"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg, err := service.buildEmailMessage(tc.from, tc.to, tc.subject, "<p>body</p>")
			if !errors.Is(err, errUnsafeEmailHeader) {
				t.Fatalf("want errUnsafeEmailHeader, got err=%v", err)
			}
			if msg != "" {
				t.Errorf("want empty message on rejection, got:\n%s", msg)
			}
		})
	}
}

func TestEmailService_GenerateContactEmailBody(t *testing.T) {
	service := newTestEmailService(&config.EmailConfig{})
	msg := &models.ContactMessage{Name: "John", Email: "john@example.com", Subject: "Test", Message: "Hello"}

	body, err := service.generateContactEmailBody(msg)
	assert.NoError(t, err)
	assert.Contains(t, body, "John")
	assert.Contains(t, body, "john@example.com")
	assert.Contains(t, body, "<!DOCTYPE html>")
	assert.Contains(t, body, "New Contact Form Submission")
}

func TestEmailService_ContactSubject(t *testing.T) {
	cases := []struct {
		blogTitle string
		input     string
		want      string
	}{
		{"TestBlog", "Hello", "[TestBlog] Contact Form: Hello"},
		{"notes.1mb.dev", "Bug report", "[notes.1mb.dev] Contact Form: Bug report"},
		{"My Awesome Blog", "Question about post", "[My Awesome Blog] Contact Form: Question about post"},
		{"TestBlog", "", "[TestBlog] Contact Form: "},
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	for _, tc := range cases {
		t.Run(tc.blogTitle+"|"+tc.input, func(t *testing.T) {
			svc := NewEmailService(&config.EmailConfig{}, tc.blogTitle, 0, logger)
			assert.Equal(t, tc.want, svc.contactSubject(tc.input))
		})
	}
}

func TestSMTPBudget(t *testing.T) {
	for _, tc := range []struct {
		write, want time.Duration
	}{
		{0, smtpTimeout},
		{15 * time.Second, 10 * time.Second},
		{60 * time.Second, smtpTimeout},
		{900 * time.Millisecond, 600 * time.Millisecond},
	} {
		assert.Equal(t, tc.want, smtpBudget(tc.write), "write timeout %v", tc.write)
	}
}

// A shortened deadline is said once at startup, and only where the form is on.
func TestNewEmailService_WarnsWhenWriteTimeoutShortensDeadline(t *testing.T) {
	working := config.EmailConfig{Host: "smtp.example.com", Port: 587, Username: "u", Password: "p", From: "blog@example.com", To: "me@example.com"}
	for _, tc := range []struct {
		name  string
		cfg   config.EmailConfig
		write time.Duration
		warn  bool
	}{
		{"default write timeout", working, 15 * time.Second, false},
		{"short write timeout", working, 3 * time.Second, true},
		{"short write timeout, email off", config.EmailConfig{Port: 587, From: "noreply@yourdomain.com"}, 3 * time.Second, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			svc := NewEmailService(&tc.cfg, testBlogTitle, tc.write, slog.New(slog.NewTextHandler(&buf, nil)))
			assert.Equal(t, tc.warn, strings.Contains(buf.String(), "SERVER_WRITE_TIMEOUT shortens"), buf.String())
			if tc.warn {
				assert.Equal(t, 2*time.Second, svc.smtpTimeout)
			}
		})
	}
}

// Header bytes are 7-bit: a non-ASCII display name or subject goes out as an
// RFC 2047 encoded word, and a mail reader decodes it back to the original.
func TestEmailService_BuildEmailMessage_EncodesNonASCIIHeaders(t *testing.T) {
	service := newTestEmailService(&config.EmailConfig{})
	from, to, subject := "Blög <blog@example.com>", "Zoë <owner@example.com>", "[Café] Contact Form: Grüße"
	raw, err := service.buildEmailMessage(from, to, subject, "<p>Body</p>")
	require.NoError(t, err)

	head, _, _ := strings.Cut(raw, "\r\n\r\n")
	for i := 0; i < len(head); i++ {
		if head[i] >= 0x80 {
			t.Fatalf("header block carries 8-bit bytes:\n%s", head)
		}
	}

	msg, err := mail.ReadMessage(strings.NewReader(raw))
	require.NoError(t, err)
	var dec mime.WordDecoder
	got, err := dec.DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, subject, got)
	for _, h := range []struct{ name, want string }{{"From", "Blög"}, {"To", "Zoë"}} {
		addr, parseErr := mail.ParseAddress(msg.Header.Get(h.name))
		require.NoError(t, parseErr, h.name)
		assert.Equal(t, h.want, addr.Name, h.name)
	}

	// ASCII values are left exactly as configured.
	raw, err = service.buildEmailMessage("Blog <blog@example.com>", "owner@example.com", "Hi", "")
	require.NoError(t, err)
	assert.Contains(t, raw, "From: Blog <blog@example.com>\r\nTo: owner@example.com\r\nSubject: Hi\r\n")
}

// RFC 5322 caps a header line at 998 octets. A 100-character CJK subject (the
// contact form's maximum) encodes to more than that on one line, so encoded
// words fold onto continuation lines.
func TestEmailService_BuildEmailMessage_FoldsLongEncodedHeaders(t *testing.T) {
	service := newTestEmailService(&config.EmailConfig{})
	subject := service.contactSubject(strings.Repeat("漢", 100))
	raw, err := service.buildEmailMessage("blog@example.com", "owner@example.com", subject, "")
	require.NoError(t, err)

	head, _, _ := strings.Cut(raw, "\r\n\r\n")
	for _, line := range strings.Split(head, "\r\n") {
		if len(line) > 998 {
			t.Fatalf("header line is %d octets, over 998: %.60s...", len(line), line)
		}
	}
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	require.NoError(t, err)
	var dec mime.WordDecoder
	got, err := dec.DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, subject, got)
}
