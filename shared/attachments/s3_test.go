package attachments

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeekableBodyCopiesUnseekableReader(t *testing.T) {
	src := io.NopCloser(strings.NewReader("photo-bytes"))
	got, cleanup, err := seekableBody(src)
	require.NoError(t, err)

	defer cleanup()

	first, err := io.ReadAll(got)
	require.NoError(t, err)
	assert.Equal(t, "photo-bytes", string(first))

	_, err = got.Seek(0, io.SeekStart)
	require.NoError(t, err)
	second, err := io.ReadAll(got)
	require.NoError(t, err)
	assert.Equal(t, "photo-bytes", string(second))
}

func TestSeekableBodyKeepsReadSeeker(t *testing.T) {
	src := strings.NewReader("already-seekable")
	got, cleanup, err := seekableBody(src)
	require.NoError(t, err)

	defer cleanup()

	assert.Equal(t, src, got)
}
