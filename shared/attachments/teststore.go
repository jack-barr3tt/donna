package attachments

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

// NewTestStore starts an in-process S3 server and returns a store pointed at it.
func NewTestStore(t *testing.T) *S3Store {
	t.Helper()

	faker := gofakes3.New(s3mem.New())
	srv := httptest.NewServer(faker.Server())
	t.Cleanup(srv.Close)

	store, err := NewS3Store(context.Background(), S3Config{
		Endpoint:  srv.URL,
		Region:    "us-east-1",
		Bucket:    "donna",
		AccessKey: "test",
		SecretKey: "test",
	})
	if err != nil {
		t.Fatalf("test s3 store: %v", err)
	}

	return store
}
