package attachments

import (
	"io"
	"strings"
	"testing"
)

func TestSeekableBodyCopiesUnseekableReader(t *testing.T) {
	src := io.NopCloser(strings.NewReader("photo-bytes"))
	got, cleanup, err := seekableBody(src)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	first, err := io.ReadAll(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != "photo-bytes" {
		t.Fatalf("first read = %q", first)
	}
	if _, err := got.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	second, err := io.ReadAll(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(second) != "photo-bytes" {
		t.Fatalf("second read = %q", second)
	}
}

func TestSeekableBodyKeepsReadSeeker(t *testing.T) {
	src := strings.NewReader("already-seekable")
	got, cleanup, err := seekableBody(src)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if got != src {
		t.Fatal("expected the original seekable reader")
	}
}
