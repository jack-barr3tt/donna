// Package attachments stores capture files and runs retention (spec §6.2).
package attachments

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/store"
)

const defaultCopyBuffer = 32 << 10

var (
	// ErrNotFound is returned when the attachment row or object is missing.
	ErrNotFound = errors.New("attachment not found")
	// ErrConflict is returned when the same ID is uploaded with different bytes.
	ErrConflict = errors.New("attachment hash mismatch")
	// ErrInvalid is returned for a malformed upload.
	ErrInvalid = errors.New("invalid attachment")
	// ErrTooLarge is returned when the body exceeds the configured size limit.
	ErrTooLarge = errors.New("attachment too large")
	// ErrPurged is returned when the object has been deleted by retention.
	ErrPurged = errors.New("attachment purged")
)

// Attachment is a stored attachment row.
type Attachment struct {
	ID          uuid.UUID
	CaptureID   uuid.UUID
	Kind        string
	ContentType string
	Bytes       *int64
	SHA256      *string
	Width       *int
	Height      *int
	StoragePath *string
	UploadedAt  *time.Time
	PurgedAt    *time.Time
}

// ListImages returns a capture's image attachments in insertion order.
func (s *Service) ListImages(ctx context.Context, captureID uuid.UUID) ([]Attachment, error) {
	rows, err := s.db.ListImageAttachments(ctx, captureID)
	if err != nil {
		return nil, err
	}

	return fromStoreAttachments(rows), nil
}

// ListByCaptureIDs returns attachment metadata for the given captures.
func (s *Service) ListByCaptureIDs(ctx context.Context, ids []uuid.UUID) ([]Attachment, error) {
	if len(ids) == 0 {
		return []Attachment{}, nil
	}

	rows, err := s.db.ListAttachmentsByCaptureIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	return fromStoreAttachments(rows), nil
}

// Service stores attachment bytes in a BlobStore and updates rows.
type Service struct {
	db          *store.Store
	captures    *captures.Service
	store       BlobStore
	maxBytes    int64
	copyBuffer  int
	audioAfter  time.Duration
	imagesAfter time.Duration
	now         func() time.Time
}

// Options configures an attachments service.
type Options struct {
	Store               BlobStore
	MaxBytes            int64
	CopyBuffer          int
	AudioAfterResolved  time.Duration
	ImagesAfterResolved time.Duration
	Now                 func() time.Time
}

// New returns an attachments service.
func New(pool *pgxpool.Pool, capSvc *captures.Service, opt Options) (*Service, error) {
	if opt.Store == nil {
		return nil, fmt.Errorf("blob store is required")
	}

	if opt.MaxBytes <= 0 {
		return nil, fmt.Errorf("storage max bytes must be greater than 0")
	}

	buf := opt.CopyBuffer
	if buf <= 0 {
		buf = defaultCopyBuffer
	}

	now := opt.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	return &Service{
		db:          store.New(pool),
		captures:    capSvc,
		store:       opt.Store,
		maxBytes:    opt.MaxBytes,
		copyBuffer:  buf,
		audioAfter:  opt.AudioAfterResolved,
		imagesAfter: opt.ImagesAfterResolved,
		now:         now,
	}, nil
}

// CopyBuffer is the streaming copy buffer size, used by tests.
func (s *Service) CopyBuffer() int { return s.copyBuffer }

// MaxBytes is the configured upload size limit.
func (s *Service) MaxBytes() int64 { return s.maxBytes }

// Upload streams body to the blob store, hashes it, and records the upload.
// size is the Content-Length, or -1 if unknown. The same ID and hash is a
// no-op. A different hash returns ErrConflict.
func (s *Service) Upload(ctx context.Context, id, captureID uuid.UUID, contentType string, body io.Reader, size int64) (Attachment, error) {
	if id == uuid.Nil || captureID == uuid.Nil {
		return Attachment{}, fmt.Errorf("%w: id", ErrInvalid)
	}

	contentType = mediaType(contentType)
	if contentType == "" {
		return Attachment{}, fmt.Errorf("%w: content_type", ErrInvalid)
	}

	if body == nil {
		body = bytes.NewReader(nil)
		size = 0
	}

	if size > s.maxBytes {
		return Attachment{}, ErrTooLarge
	}

	existing, err := s.get(ctx, s.db, id)
	if err != nil {
		return Attachment{}, err
	}

	if existing.CaptureID != captureID {
		return Attachment{}, ErrNotFound
	}

	if existing.PurgedAt != nil {
		return Attachment{}, ErrPurged
	}

	if mediaType(existing.ContentType) != contentType {
		return Attachment{}, fmt.Errorf("%w: content_type", ErrInvalid)
	}

	tmpKey := "tmp/" + uuid.NewString()

	sum, n, err := s.putHashed(ctx, tmpKey, contentType, body, size)
	if err != nil {
		_ = s.store.Delete(ctx, tmpKey)
		return Attachment{}, err
	}
	defer func() { _ = s.store.Delete(ctx, tmpKey) }()

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Attachment{}, fmt.Errorf("begin upload: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	st := s.db.Using(tx)

	att, err := s.getForUpdate(ctx, st, id)
	if err != nil {
		return Attachment{}, err
	}

	if att.CaptureID != captureID {
		return Attachment{}, ErrNotFound
	}

	if att.PurgedAt != nil {
		return Attachment{}, ErrPurged
	}

	if att.UploadedAt != nil {
		if att.SHA256 != nil && *att.SHA256 == sum {
			if err := tx.Commit(ctx); err != nil {
				return Attachment{}, fmt.Errorf("commit upload: %w", err)
			}

			return att, nil
		}

		return Attachment{}, ErrConflict
	}

	key := id.String()
	if err := s.store.Copy(ctx, tmpKey, key); err != nil {
		return Attachment{}, fmt.Errorf("store attachment: %w", err)
	}

	var width, height *int

	if att.Kind == "image" {
		if w, h, ok := s.imageSize(ctx, key); ok {
			width, height = &w, &h
		}
	}

	now := s.now()
	if err := st.RecordAttachmentUpload(ctx, id, n, sum, width, height, key, now); err != nil {
		_ = s.store.Delete(ctx, key)
		return Attachment{}, err
	}

	if err := s.captures.ReleaseAttachmentsTx(ctx, tx, captureID); err != nil {
		return Attachment{}, err
	}

	att, err = s.get(ctx, st, id)
	if err != nil {
		return Attachment{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Attachment{}, fmt.Errorf("commit upload: %w", err)
	}

	return att, nil
}

// Open returns the stored object for download. Missing or purged objects return ErrNotFound.
func (s *Service) Open(ctx context.Context, id uuid.UUID) (Attachment, io.ReadCloser, error) {
	att, err := s.get(ctx, s.db, id)
	if err != nil {
		return Attachment{}, nil, err
	}

	if att.PurgedAt != nil || att.UploadedAt == nil || att.StoragePath == nil {
		return Attachment{}, nil, ErrNotFound
	}

	body, err := s.store.Get(ctx, *att.StoragePath)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Attachment{}, nil, ErrNotFound
		}

		return Attachment{}, nil, err
	}

	return att, body, nil
}

// Purge deletes objects past the retention period and sets purged_at.
func (s *Service) Purge(ctx context.Context) error {
	now := s.now()
	if err := s.purgeKind(ctx, "audio", s.audioAfter, now); err != nil {
		return err
	}

	return s.purgeKind(ctx, "image", s.imagesAfter, now)
}

func (s *Service) purgeKind(ctx context.Context, kind string, after time.Duration, now time.Time) error {
	if after <= 0 {
		return nil
	}

	cutoff := now.Add(-after)

	items, err := s.db.ListExpiredAttachments(ctx, kind, cutoff)
	if err != nil {
		return err
	}

	for _, it := range items {
		if it.Path != nil && *it.Path != "" {
			if err := s.store.Delete(ctx, *it.Path); err != nil {
				return fmt.Errorf("delete attachment object: %w", err)
			}
		}

		if err := s.db.MarkAttachmentPurged(ctx, it.ID, now); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) putHashed(ctx context.Context, key, contentType string, body io.Reader, size int64) (string, int64, error) {
	hasher := sha256.New()
	limited := io.LimitReader(body, s.maxBytes+1)
	buffered := bufio.NewReaderSize(limited, s.copyBuffer)
	counted := &countReader{r: io.TeeReader(buffered, hasher)}

	putSize := size
	if size > s.maxBytes {
		putSize = s.maxBytes + 1
	}

	if err := s.store.Put(ctx, key, counted, putSize, contentType); err != nil {
		return "", 0, fmt.Errorf("write attachment: %w", err)
	}

	if counted.n > s.maxBytes {
		return "", 0, ErrTooLarge
	}

	return hex.EncodeToString(hasher.Sum(nil)), counted.n, nil
}

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)

	return n, err
}

func (s *Service) get(ctx context.Context, st *store.Store, id uuid.UUID) (Attachment, error) {
	att, err := st.GetAttachment(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Attachment{}, ErrNotFound
		}

		return Attachment{}, err
	}

	return fromStoreAttachment(att), nil
}

func (s *Service) getForUpdate(ctx context.Context, st *store.Store, id uuid.UUID) (Attachment, error) {
	att, err := st.GetAttachmentForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Attachment{}, ErrNotFound
		}

		return Attachment{}, err
	}

	return fromStoreAttachment(att), nil
}

func fromStoreAttachments(rows []store.Attachment) []Attachment {
	out := make([]Attachment, 0, len(rows))
	for _, row := range rows {
		out = append(out, fromStoreAttachment(row))
	}

	return out
}

func fromStoreAttachment(att store.Attachment) Attachment {
	return Attachment{
		ID:          att.ID,
		CaptureID:   att.CaptureID,
		Kind:        att.Kind,
		ContentType: att.ContentType,
		Bytes:       att.Bytes,
		SHA256:      att.SHA256,
		Width:       att.Width,
		Height:      att.Height,
		StoragePath: att.StoragePath,
		UploadedAt:  att.UploadedAt,
		PurgedAt:    att.PurgedAt,
	}
}

func mediaType(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	media, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return raw
	}

	return media
}

func (s *Service) imageSize(ctx context.Context, key string) (int, int, bool) {
	body, err := s.store.Get(ctx, key)
	if err != nil {
		return 0, 0, false
	}
	defer func() { _ = body.Close() }()

	cfg, _, err := image.DecodeConfig(body)
	if err != nil {
		return 0, 0, false
	}

	return cfg.Width, cfg.Height, true
}
