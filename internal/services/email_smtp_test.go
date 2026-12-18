package services

import (
	"bufio"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/models"
)

// fakeSMTP accepts one connection and hands it to serve.
func fakeSMTP(t *testing.T, addr string, serve func(net.Conn)) int {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil && addr == "[::1]:0" {
		t.Skip("no IPv6 loopback")
	}
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		serve(conn)
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// smtpTestService sets the conversation deadline: short where the test waits for
// it to fire, long where the whole exchange must fit inside it.
func smtpTestService(host string, port int, timeout time.Duration) *EmailService {
	svc := newTestEmailService(&config.EmailConfig{
		Host: host, Port: port, Username: "u", Password: "p",
		From: "blog@example.com", To: "owner@example.com",
	})
	svc.smtpTimeout = timeout
	return svc
}

var testContact = &models.ContactMessage{Name: "A", Email: "a@example.com", Subject: "Hi", Message: "Hello"}

func sendWithin(t *testing.T, svc *EmailService, limit time.Duration) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- svc.SendContactMessage(testContact) }()
	select {
	case err := <-done:
		return err
	case <-time.After(limit):
		t.Fatalf("send still blocked after %v", limit)
		return nil
	}
}

func TestSendContactMessage_StalledServerTimesOut(t *testing.T) {
	silent := fakeSMTP(t, "127.0.0.1:0", func(c net.Conn) { _, _ = bufio.NewReader(c).ReadString(0) })
	require.ErrorIs(t, sendWithin(t, smtpTestService("127.0.0.1", silent, 200*time.Millisecond), 3*time.Second), os.ErrDeadlineExceeded)

	afterHello := fakeSMTP(t, "127.0.0.1:0", func(c net.Conn) {
		_, _ = c.Write([]byte("220 fake\r\n"))
		_, _ = bufio.NewReader(c).ReadString(0)
	})
	require.ErrorIs(t, sendWithin(t, smtpTestService("127.0.0.1", afterHello, 200*time.Millisecond), 3*time.Second), os.ErrDeadlineExceeded)
}

func TestSendContactMessage_DeliversThroughAuth(t *testing.T) {
	got := make(chan string, 1)
	port := fakeSMTP(t, "127.0.0.1:0", authServer(got, true))

	require.NoError(t, sendWithin(t, smtpTestService("127.0.0.1", port, 2*time.Second), 3*time.Second))
	select {
	case msg := <-got:
		assert.Contains(t, msg, "Subject: [TestBlog] Contact Form: Hi")
	case <-time.After(time.Second):
		t.Fatal("server never received the message")
	}
}

// Once DATA is accepted the message is the server's; a stalled QUIT must not
// report it unsent, or the visitor resends and the owner gets two copies.
func TestSendContactMessage_AcceptedMessageIgnoresQuit(t *testing.T) {
	got := make(chan string, 1)
	port := fakeSMTP(t, "127.0.0.1:0", authServer(got, false))

	require.NoError(t, sendWithin(t, smtpTestService("127.0.0.1", port, time.Second), 3*time.Second))
	assert.NotEmpty(t, <-got)
}

func TestSendContactMessage_IPv6LiteralHost(t *testing.T) {
	t.Run("bare literal delivers", func(t *testing.T) {
		got := make(chan string, 1)
		port := fakeSMTP(t, "[::1]:0", authServer(got, true))
		svc := smtpTestService("::1", port, 2*time.Second)

		require.NoError(t, sendWithin(t, svc, 3*time.Second))
		select {
		case msg := <-got:
			assert.Contains(t, msg, "Subject: [TestBlog] Contact Form: Hi")
		case <-time.After(time.Second):
			t.Fatal("server never received the message")
		}
	})

	// PlainAuth refuses "[::1]" over plaintext (it exempts only the bare
	// loopback names), so only the dial is asserted.
	t.Run("bracketed literal dials", func(t *testing.T) {
		port := fakeSMTP(t, "[::1]:0", authServer(make(chan string, 1), true))
		svc := smtpTestService("[::1]", port, 2*time.Second)

		var addrErr *net.AddrError
		err := sendWithin(t, svc, 3*time.Second)
		require.False(t, errors.As(err, &addrErr), "%v", err)
	})
}

// net/smtp writes MAIL FROM and RCPT TO arguments between angle brackets as
// given, so a display-name address must reach the envelope bare.
func TestSendContactMessage_DisplayNameEnvelope(t *testing.T) {
	got := make(chan string, 1)
	port := fakeSMTP(t, "127.0.0.1:0", authServer(got, true))
	svc := newTestEmailService(&config.EmailConfig{
		Host: "127.0.0.1", Port: port, Username: "u", Password: "p",
		From: "Blog <blog@example.com>", To: "Jane <owner@example.com>",
	})

	require.NoError(t, sendWithin(t, svc, 3*time.Second))
	select {
	case msg := <-got:
		assert.Contains(t, msg, "MAIL FROM:<blog@example.com>\r\n")
		assert.Contains(t, msg, "RCPT TO:<owner@example.com>\r\n")
		assert.Contains(t, msg, "From: Blog <blog@example.com>\r\n")
		assert.Contains(t, msg, "To: Jane <owner@example.com>\r\n")
	case <-time.After(time.Second):
		t.Fatal("server never received the message")
	}
}

func TestSendContactMessage_QuotedLocalPartEnvelope(t *testing.T) {
	got := make(chan string, 1)
	port := fakeSMTP(t, "127.0.0.1:0", authServer(got, true))
	svc := newTestEmailService(&config.EmailConfig{
		Host: "127.0.0.1", Port: port, Username: "u", Password: "p",
		From: `"blog desk"@example.com`, To: `Jane <"jane doe"@example.com>`,
	})

	require.NoError(t, sendWithin(t, svc, 3*time.Second))
	select {
	case msg := <-got:
		assert.Contains(t, msg, "MAIL FROM:<\"blog desk\"@example.com>\r\n")
		assert.Contains(t, msg, "RCPT TO:<\"jane doe\"@example.com>\r\n")
	case <-time.After(time.Second):
		t.Fatal("server never received the message")
	}
}

// authServer speaks just enough SMTP with AUTH PLAIN; answerQuit false stalls on QUIT.
// got receives the MAIL and RCPT lines followed by the message.
func authServer(got chan<- string, answerQuit bool) func(net.Conn) {
	return func(c net.Conn) {
		r := bufio.NewReader(c)
		reply := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
		reply("220 fake")
		var data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					got <- data.String()
					reply("250 queued")
					continue
				}
				data.WriteString(line)
				continue
			}
			switch cmd := strings.ToUpper(strings.Fields(line)[0]); cmd {
			case "EHLO":
				reply("250-fake")
				reply("250 AUTH PLAIN")
			case "AUTH":
				reply("235 ok")
			case "MAIL", "RCPT":
				data.WriteString(line)
				reply("250 ok")
			case "DATA":
				inData = true
				reply("354 go")
			case "QUIT":
				if answerQuit {
					reply("221 bye")
					return
				}
			default:
				reply("502 no")
			}
		}
	}
}
