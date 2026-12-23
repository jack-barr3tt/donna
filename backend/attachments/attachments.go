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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/captures"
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
	rows, err := s.pool.Query(ctx, attachmentSelect+`
		WHERE deleted_at IS NULL AND capture_id = $1 AND kind = 'image'
		ORDER BY seq
	`, captureID)
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	defer rows.Close()

	var out []Attachment

	for rows.Next() {
		att, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, att)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}

	if out == nil {
		out = []Attachment{}
	}

	return out, nil
}

// ListByCaptureIDs returns attachment metadata for the given captures.
func (s *Service) ListByCaptureIDs(ctx context.Context, ids []uuid.UUID) ([]Attachment, error) {
	if len(ids) == 0 {
		return []Attachment{}, nil
	}

	rows, err := s.pool.Query(ctx, attachmentSelect+`
		WHERE deleted_at IS NULL AND capture_id = ANY($1)
		ORDER BY capture_id, id
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	defer rows.Close()

	var out []Attachment

	for rows.Next() {
		att, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, att)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}

	if out == nil {
		out = []Attachment{}
	}

	return out, nil
}

// Service stores attachment bytes in a BlobStore and updates rows.
type Service struct {
	pool        *pgxpool.Pool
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
		pool:        pool,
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

	existing, err := s.get(ctx, s.pool, id)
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

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Attachment{}, fmt.Errorf("begin upload: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	att, err := s.getForUpdate(ctx, tx, id)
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
	if _, err := tx.Exec(ctx, `
		UPDATE attachments
		SET bytes = $2, sha256 = $3, width = $4, height = $5,
		    storage_path = $6, uploaded_at = $7
		WHERE id = $1
	`, id, n, sum, width, height, key, now); err != nil {
		_ = s.store.Delete(ctx, key)
		return Attachment{}, fmt.Errorf("record upload: %w", err)
	}

	if err := s.captures.ReleaseAttachmentsTx(ctx, tx, captureID); err != nil {
		return Attachment{}, err
	}

	att, err = s.get(ctx, tx, id)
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
	att, err := s.get(ctx, s.pool, id)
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

	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.storage_path
		FROM attachments a
		JOIN captures c ON c.id = a.capture_id
		WHERE a.kind = $1
		  AND a.purged_at IS NULL
		  AND a.uploaded_at IS NOT NULL
		  AND c.resolved_at IS NOT NULL
		  AND c.resolved_at <= $2
		  AND c.deleted_at IS NULL
	`, kind, cutoff)
	if err != nil {
		return fmt.Errorf("list expired %s: %w", kind, err)
	}
	defer rows.Close()

	type item struct {
		id   uuid.UUID
		path *string
	}

	var items []item

	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.path); err != nil {
			return fmt.Errorf("scan expired attachment: %w", err)
		}

		items = append(items, it)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("list expired %s: %w", kind, err)
	}

	for _, it := range items {
		if it.path != nil && *it.path != "" {
			if err := s.store.Delete(ctx, *it.path); err != nil {
				return fmt.Errorf("delete attachment object: %w", err)
			}
		}

		if _, err := s.pool.Exec(ctx, `
			UPDATE attachments SET purged_at = $2 WHERE id = $1 AND purged_at IS NULL
		`, it.id, now); err != nil {
			return fmt.Errorf("mark purged: %w", err)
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

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Service) get(ctx context.Context, q querier, id uuid.UUID) (Attachment, error) {
	return scanAttachment(q.QueryRow(ctx, attachmentSelect+` WHERE id = $1 AND deleted_at IS NULL`, id))
}

func (s *Service) getForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Attachment, error) {
	return scanAttachment(tx.QueryRow(ctx, attachmentSelect+` WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, id))
}

const attachmentSelect = `
	SELECT id, capture_id, kind, content_type, bytes, sha256, width, height,
	       storage_path, uploaded_at, purged_at
	FROM attachments
`

func scanAttachment(row rowScanner) (Attachment, error) {
	var att Attachment

	err := row.Scan(
		&att.ID, &att.CaptureID, &att.Kind, &att.ContentType, &att.Bytes, &att.SHA256,
		&att.Width, &att.Height, &att.StoragePath, &att.UploadedAt, &att.PurgedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Attachment{}, ErrNotFound
		}

		return Attachment{}, fmt.Errorf("scan attachment: %w", err)
	}

	return att, nil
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
