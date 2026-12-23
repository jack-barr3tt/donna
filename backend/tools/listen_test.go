package tools_test

import (
	"net"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func listenSame(t *testing.T, rawURL string) net.Listener {
	t.Helper()

	u, err := url.Parse(rawURL)
	require.NoError(t, err)
	ln, err := net.Listen("tcp", u.Host)
	require.NoError(t, err, "listen %s", u.Host)

	return ln
}
