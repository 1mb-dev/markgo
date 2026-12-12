package serve

import (
	"testing"

	"github.com/1mb-dev/markgo/internal/config"
)

func TestListenAddr(t *testing.T) {
	for _, tc := range []struct{ bind, want string }{
		{"", ":3000"},
		{"127.0.0.1", "127.0.0.1:3000"},
		{"::1", "[::1]:3000"},
	} {
		if got := listenAddr(&config.Config{BindAddress: tc.bind, Port: 3000}); got != tc.want {
			t.Errorf("listenAddr(%q)=%q want %q", tc.bind, got, tc.want)
		}
	}
}
