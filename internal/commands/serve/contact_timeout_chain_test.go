package serve

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/middleware"
)

// The contact send is synchronous, so a mail server slower than
// SERVER_WRITE_TIMEOUT used to cut the visitor's connection: they saw a network
// error, resent, and the owner got the message twice when it did arrive.
// Through a real http.Server, since a recorder ignores WriteTimeout.
func TestContact_StalledMailServerStillAnswersWithinWriteTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			t.Cleanup(func() { _ = conn.Close() }) // accept, never greet
		}
	}()

	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("GIN_MODE", "")
	t.Setenv("ADMIN_USERNAME", "")
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("ARTICLES_PATH", t.TempDir())
	t.Setenv("UPLOAD_PATH", t.TempDir())
	t.Setenv("ORPHAN_SWEEP_DISABLED", "true")
	t.Setenv("STATIC_PATH", "")
	t.Setenv("TEMPLATES_PATH", "")
	t.Setenv("SERVER_WRITE_TIMEOUT", "900ms")
	t.Setenv("EMAIL_HOST", "127.0.0.1")
	t.Setenv("EMAIL_PORT", strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
	t.Setenv("EMAIL_USERNAME", "u")
	t.Setenv("EMAIL_PASSWORD", "p")
	t.Setenv("EMAIL_FROM", "blog@example.com")
	t.Setenv("EMAIL_TO", "owner@example.com")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	router, _, err := setupServer(cfg, discardLogger())
	if err != nil {
		t.Fatalf("setupServer: %v", err)
	}
	t.Cleanup(middleware.ShutdownRateLimiters)

	srv := httptest.NewUnstartedServer(router)
	srv.Config.WriteTimeout = cfg.Server.WriteTimeout
	srv.Start()
	t.Cleanup(srv.Close)

	body := `{"name":"Visitor","email":"v@example.com","subject":"Hello there","message":"A message long enough."}`
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(srv.URL+"/contact", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("visitor got no response: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("status=%d want 500 (send failed, visitor told so)", resp.StatusCode)
	}
}
