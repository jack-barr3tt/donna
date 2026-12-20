package attachments

import (
	"context"
	"io"
)

// BlobStore stores attachment bytes. Production uses RustFS over the S3 API.
type BlobStore interface {
	Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Copy(ctx context.Context, src, dst string) error
	Delete(ctx context.Context, key string) error
}
