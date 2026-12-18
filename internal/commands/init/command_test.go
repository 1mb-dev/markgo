package init

import (
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateEnvFile_QuickEmailFromParses(t *testing.T) {
	dir := t.TempDir()
	cfg := getQuickDefaults()
	if err := createEnvFile(dir, &cfg); err != nil {
		t.Fatal(err)
	}
	env, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(env), "\n") {
		if from, ok := strings.CutPrefix(line, "EMAIL_FROM="); ok {
			if _, err := mail.ParseAddress(from); err != nil {
				t.Fatalf("EMAIL_FROM=%q: %v", from, err)
			}
			return
		}
	}
	t.Fatal(".env has no EMAIL_FROM line")
}

func TestEmailDomain(t *testing.T) {
	tests := map[string]string{
		"localhost:3000":      "localhost",
		"example.com:8443":    "example.com",
		"yourdomain.com":      "yourdomain.com",
		"https://example.com": "https://example.com",
	}
	for in, want := range tests {
		if got := emailDomain(in); got != want {
			t.Errorf("emailDomain(%q) = %q, want %q", in, got, want)
		}
	}
}
