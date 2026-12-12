package config

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The middleware compares the Origin header byte for byte, and browsers send
// it lowercased with no path and no default port. An entry in any other shape
// never matches, so it fails the load instead of silently granting nothing.
func TestLoad_NormalizesCORSOrigins(t *testing.T) {
	clearEnvVars()
	defer clearEnvVars()

	t.Setenv("ARTICLES_PATH", t.TempDir())
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://A.Example/, http://b.example:80,https://c.example:443,https://d.example:8443")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, []string{"https://a.example", "http://b.example", "https://c.example", "https://d.example:8443"}, cfg.CORS.AllowedOrigins)
}

func TestLoad_RejectsCORSOriginsThatCannotMatch(t *testing.T) {
	for _, bad := range []string{
		"null",
		"*",
		"a.example",
		"ftp://a.example",
		"https://",
		"https://a.example/path",
		"https://user@a.example",
		"https://a.example?x=1",
		"https://a.example?",
		"https://a.example#frag",
		"https://a.example#",
	} {
		t.Run(bad, func(t *testing.T) {
			clearEnvVars()
			defer clearEnvVars()
			t.Setenv("CORS_ALLOWED_ORIGINS", "https://ok.example,"+bad)
			_, err := Load()
			require.Error(t, err, bad)
			assert.Contains(t, err.Error(), strconv.Quote(bad), "the error names the entry")
		})
	}
}
