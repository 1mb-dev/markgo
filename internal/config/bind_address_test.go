package config

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_BindAddress(t *testing.T) {
	articles := t.TempDir()
	for _, ok := range []string{"", "127.0.0.1", "::1", "10.0.0.5", "0.0.0.0"} {
		clearEnvVars()
		t.Setenv("ARTICLES_PATH", articles)
		t.Setenv("BIND_ADDRESS", ok)
		cfg, err := Load()
		require.NoError(t, err, ok)
		assert.Equal(t, ok, cfg.BindAddress)
	}
	for _, bad := range []string{"localhost", "example.com", "127.0.0.1:3000", "[::1]"} {
		clearEnvVars()
		t.Setenv("ARTICLES_PATH", articles)
		t.Setenv("BIND_ADDRESS", bad)
		_, err := Load()
		require.Error(t, err, bad)
		assert.Contains(t, err.Error(), strconv.Quote(bad), "the error names the value")
	}
	clearEnvVars()
}
