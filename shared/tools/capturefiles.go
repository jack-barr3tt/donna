package tools

import (
	"context"
	"fmt"
	"io"

	"github.com/google/uuid"
)

// AttachmentStore is the attachment metadata and bytes a catalogue needs.
type AttachmentStore interface {
	LookupAttachment(ctx context.Context, id uuid.UUID) (CaptureFile, error)
	OpenAttachment(ctx context.Context, id uuid.UUID) (io.ReadCloser, error)
}

type storeFiles struct {
	store AttachmentStore
}

// CaptureFiles returns a Files that reads attachments from store.
func CaptureFiles(store AttachmentStore) Files {
	if store == nil {
		return nil
	}

	return storeFiles{store: store}
}

func (s storeFiles) Lookup(ctx context.Context, id string) (CaptureFile, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return CaptureFile{}, fmt.Errorf("attachment %s is not on this capture", id)
	}

	return s.store.LookupAttachment(ctx, parsed)
}

func (s storeFiles) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, fmt.Errorf("attachment %s is not on this capture", id)
	}

	return s.store.OpenAttachment(ctx, parsed)
}
