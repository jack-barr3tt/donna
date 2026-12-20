package attachments_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/internal/testdb"
	"github.com/jack-barr3tt/donna/backend/jobs"
)

func TestUploadIdempotentAndConflict(t *testing.T) {
	svc, capSvc, pool, store := start(t, attachments.Options{})
	ctx := context.Background()

	captureID := uuid.New()
	attID := uuid.New()
	createPhoto(t, capSvc, captureID, attID)

	payload := []byte("same-bytes")
	first, err := svc.Upload(ctx, attID, captureID, "image/png", bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		t.Fatal(err)
	}
	if first.SHA256 == nil || *first.SHA256 != hashOf(payload) {
		t.Fatalf("sha256 = %v", first.SHA256)
	}

	again, err := svc.Upload(ctx, attID, captureID, "image/png", bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		t.Fatal(err)
	}
	if again.UploadedAt == nil || first.UploadedAt == nil || !again.UploadedAt.Equal(*first.UploadedAt) {
		t.Fatalf("reupload changed uploaded_at: %v vs %v", again.UploadedAt, first.UploadedAt)
	}

	_, err = svc.Upload(ctx, attID, captureID, "image/png", bytes.NewReader([]byte("other-bytes")), int64(len("other-bytes")))
	if !errors.Is(err, attachments.ErrConflict) {
		t.Fatalf("conflict err = %v", err)
	}

	got := readObject(t, store, attID.String())
	if !bytes.Equal(got, payload) {
		t.Fatalf("stored = %q", got)
	}
	_ = pool
}

func TestFinalImageQueuesOnceConcurrently(t *testing.T) {
	svc, capSvc, pool, _ := start(t, attachments.Options{})
	ctx := context.Background()

	captureID := uuid.New()
	a := uuid.New()
	b := uuid.New()
	if _, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         captureID,
		Source:     "photo",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{
			{ID: a, Kind: "image", ContentType: "image/png"},
			{ID: b, Kind: "image", ContentType: "image/png"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		payload := pngBytes(t, 2, 3)
		_, err := svc.Upload(ctx, a, captureID, "image/png", bytes.NewReader(payload), int64(len(payload)))
		errCh <- err
	}()
	go func() {
		defer wg.Done()
		payload := pngBytes(t, 4, 5)
		_, err := svc.Upload(ctx, b, captureID, "image/png", bytes.NewReader(payload), int64(len(payload)))
		errCh <- err
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}

	cap, err := capSvc.Get(ctx, captureID)
	if err != nil {
		t.Fatal(err)
	}
	if cap.Status != captures.StatusQueued {
		t.Fatalf("status = %s", cap.Status)
	}
	if n := jobCount(t, pool, captureID); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}

	re := pngBytes(t, 2, 3)
	att, err := svc.Upload(ctx, a, captureID, "image/png", bytes.NewReader(re), int64(len(re)))
	if err != nil {
		t.Fatal(err)
	}
	if att.Width == nil || *att.Width != 2 || att.Height == nil || *att.Height != 3 {
		t.Fatalf("size = %v x %v", att.Width, att.Height)
	}
	if n := jobCount(t, pool, captureID); n != 1 {
		t.Fatalf("jobs after reupload = %d, want 1", n)
	}
}

func TestUploadStreamsWithSmallBuffer(t *testing.T) {
	const bufSize = 64
	svc, capSvc, _, store := start(t, attachments.Options{CopyBuffer: bufSize, MaxBytes: 1 << 20})
	if svc.CopyBuffer() != bufSize {
		t.Fatalf("copy buffer = %d", svc.CopyBuffer())
	}
	ctx := context.Background()

	captureID := uuid.New()
	attID := uuid.New()
	if _, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         captureID,
		Source:     "voice",
		Body:       "remember the bins",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID:          attID,
			Kind:        "audio",
			ContentType: "audio/mp4",
		}},
	}); err != nil {
		t.Fatal(err)
	}

	payload := bytes.Repeat([]byte("abcd"), 1024) // 4 KiB, larger than the 64-byte buffer
	if len(payload) <= bufSize {
		t.Fatal("payload must exceed the copy buffer")
	}
	if _, err := svc.Upload(ctx, attID, captureID, "audio/mp4", bytes.NewReader(payload), int64(len(payload))); err != nil {
		t.Fatal(err)
	}
	got := readObject(t, store, attID.String())
	if !bytes.Equal(got, payload) {
		t.Fatalf("stored %d bytes, want %d", len(got), len(payload))
	}
}

func TestRetentionFakeClock(t *testing.T) {
	resolved := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	clock := resolved
	svc, capSvc, pool, store := start(t, attachments.Options{
		AudioAfterResolved:  168 * time.Hour,
		ImagesAfterResolved: 0,
		Now:                 func() time.Time { return clock },
	})
	ctx := context.Background()

	resolvedID := uuid.New()
	audioID := uuid.New()
	imageID := uuid.New()
	if _, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         resolvedID,
		Source:     "share",
		Body:       "weekend photos",
		CapturedAt: resolved,
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{
			{ID: audioID, Kind: "audio", ContentType: "audio/mp4"},
			{ID: imageID, Kind: "image", ContentType: "image/png"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Upload(ctx, audioID, resolvedID, "audio/mp4", bytes.NewReader([]byte("audio")), 5); err != nil {
		t.Fatal(err)
	}
	img := pngBytes(t, 1, 1)
	if _, err := svc.Upload(ctx, imageID, resolvedID, "image/png", bytes.NewReader(img), int64(len(img))); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE captures SET status = 'no_action', resolved_at = $2 WHERE id = $1`, resolvedID, resolved); err != nil {
		t.Fatal(err)
	}

	openID := uuid.New()
	openAudio := uuid.New()
	if _, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         openID,
		Source:     "voice",
		Body:       "still open",
		CapturedAt: resolved,
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID: openAudio, Kind: "audio", ContentType: "audio/mp4",
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Upload(ctx, openAudio, openID, "audio/mp4", bytes.NewReader([]byte("open-audio")), int64(len("open-audio"))); err != nil {
		t.Fatal(err)
	}

	requeuedID := uuid.New()
	requeuedAudio := uuid.New()
	if _, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         requeuedID,
		Source:     "voice",
		Body:       "try again",
		CapturedAt: resolved,
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID: requeuedAudio, Kind: "audio", ContentType: "audio/mp4",
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Upload(ctx, requeuedAudio, requeuedID, "audio/mp4", bytes.NewReader([]byte("requeue-audio")), int64(len("requeue-audio"))); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE captures SET status = 'no_action', resolved_at = $2 WHERE id = $1`, requeuedID, resolved); err != nil {
		t.Fatal(err)
	}
	if err := capSvc.Requeue(ctx, requeuedID, "retry"); err != nil {
		t.Fatal(err)
	}

	clock = resolved.Add(7 * 24 * time.Hour)
	if err := svc.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if err := svc.Purge(ctx); err != nil {
		t.Fatal(err)
	}

	assertPurged(t, pool, store, audioID, true)
	assertPurged(t, pool, store, imageID, false)
	assertPurged(t, pool, store, openAudio, false)
	assertPurged(t, pool, store, requeuedAudio, false)

	_, _, err := svc.Open(ctx, audioID)
	if !errors.Is(err, attachments.ErrNotFound) {
		t.Fatalf("open purged = %v", err)
	}
}

func start(t *testing.T, opt attachments.Options) (*attachments.Service, *captures.Service, *pgxpool.Pool, *attachments.MemoryStore) {
	t.Helper()
	pool := testdb.Open(t)
	capSvc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers, capSvc)
	client, err := jobs.New(pool, workers)
	if err != nil {
		t.Fatal(err)
	}
	capSvc.SetJobs(client)

	store := attachments.NewMemoryStore()
	if opt.Store == nil {
		opt.Store = store
	}
	if opt.MaxBytes == 0 {
		opt.MaxBytes = 1 << 20
	}
	svc, err := attachments.New(pool, capSvc, opt)
	if err != nil {
		t.Fatal(err)
	}
	return svc, capSvc, pool, store
}

func createPhoto(t *testing.T, capSvc *captures.Service, captureID, attID uuid.UUID) {
	t.Helper()
	if _, _, err := capSvc.Create(context.Background(), captures.CreateInput{
		ID:         captureID,
		Source:     "photo",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID: attID, Kind: "image", ContentType: "image/png",
		}},
	}); err != nil {
		t.Fatal(err)
	}
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func jobCount(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river.river_job WHERE args->>'capture_id' = $1
	`, id.String()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func assertPurged(t *testing.T, pool *pgxpool.Pool, store *attachments.MemoryStore, id uuid.UUID, want bool) {
	t.Helper()
	var purged *time.Time
	if err := pool.QueryRow(context.Background(), `SELECT purged_at FROM attachments WHERE id = $1`, id).Scan(&purged); err != nil {
		t.Fatal(err)
	}
	present := store.Has(id.String())
	if want {
		if purged == nil {
			t.Fatalf("%s: expected purged_at", id)
		}
		if present {
			t.Fatalf("%s: object still present", id)
		}
		return
	}
	if purged != nil {
		t.Fatalf("%s: unexpected purged_at", id)
	}
	if !present {
		t.Fatalf("%s: object missing", id)
	}
}

func readObject(t *testing.T, store *attachments.MemoryStore, key string) []byte {
	t.Helper()
	body, err := store.Get(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := body.Close(); err != nil {
			t.Errorf("close object: %v", err)
		}
	}()
	got, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestOpenMissing(t *testing.T) {
	svc, _, _, _ := start(t, attachments.Options{})
	_, _, err := svc.Open(context.Background(), uuid.New())
	if !errors.Is(err, attachments.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}
