package services

import (
	"bufio"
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
func fakeSMTP(t *testing.T, serve func(net.Conn)) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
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
func smtpTestService(port int, timeout time.Duration) *EmailService {
	svc := newTestEmailService(&config.EmailConfig{
		Host: "127.0.0.1", Port: port, Username: "u", Password: "p",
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
	silent := fakeSMTP(t, func(c net.Conn) { _, _ = bufio.NewReader(c).ReadString(0) })
	require.ErrorIs(t, sendWithin(t, smtpTestService(silent, 200*time.Millisecond), 3*time.Second), os.ErrDeadlineExceeded)

	afterHello := fakeSMTP(t, func(c net.Conn) {
		_, _ = c.Write([]byte("220 fake\r\n"))
		_, _ = bufio.NewReader(c).ReadString(0)
	})
	require.ErrorIs(t, sendWithin(t, smtpTestService(afterHello, 200*time.Millisecond), 3*time.Second), os.ErrDeadlineExceeded)
}

func TestSendContactMessage_DeliversThroughAuth(t *testing.T) {
	got := make(chan string, 1)
	port := fakeSMTP(t, authServer(got, true))

	require.NoError(t, sendWithin(t, smtpTestService(port, 2*time.Second), 3*time.Second))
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
	port := fakeSMTP(t, authServer(got, false))

	require.NoError(t, sendWithin(t, smtpTestService(port, time.Second), 3*time.Second))
	assert.NotEmpty(t, <-got)
}

// authServer speaks just enough SMTP with AUTH PLAIN; answerQuit false stalls on QUIT.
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
