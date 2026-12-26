package attachments_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/testdb"
)

func TestUploadIdempotentAndConflict(t *testing.T) {
	svc, capSvc, _, store := start(t, attachments.Options{})
	ctx := context.Background()

	captureID := uuid.New()
	attID := uuid.New()
	createPhoto(t, capSvc, captureID, attID)

	payload := []byte("same-bytes")
	first, err := svc.Upload(ctx, attID, captureID, "image/png", bytes.NewReader(payload), int64(len(payload)))
	require.NoError(t, err)
	require.NotNil(t, first.SHA256)
	assert.Equal(t, hashOf(payload), *first.SHA256)

	again, err := svc.Upload(ctx, attID, captureID, "image/png", bytes.NewReader(payload), int64(len(payload)))
	require.NoError(t, err)
	require.NotNil(t, again.UploadedAt)
	require.NotNil(t, first.UploadedAt)
	assert.True(t, again.UploadedAt.Equal(*first.UploadedAt))

	_, err = svc.Upload(ctx, attID, captureID, "image/png", bytes.NewReader([]byte("other-bytes")), int64(len("other-bytes")))
	require.ErrorIs(t, err, attachments.ErrConflict)

	got := readObject(t, store, attID.String())
	assert.Equal(t, payload, got)
}

func TestFinalImageQueuesOnceConcurrently(t *testing.T) {
	svc, capSvc, pool, _ := start(t, attachments.Options{})
	ctx := context.Background()

	captureID := uuid.New()
	a := uuid.New()
	b := uuid.New()
	_, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         captureID,
		Source:     "photo",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{
			{ID: a, Kind: "image", ContentType: "image/png"},
			{ID: b, Kind: "image", ContentType: "image/png"},
		},
	})
	require.NoError(t, err)

	var wg sync.WaitGroup

	errCh := make(chan error, 2)
	firstPNG := pngBytes(t, 2, 3)
	secondPNG := pngBytes(t, 4, 5)

	wg.Add(2)
	go func() {
		defer wg.Done()

		_, err := svc.Upload(ctx, a, captureID, "image/png", bytes.NewReader(firstPNG), int64(len(firstPNG)))
		errCh <- err
	}()
	go func() {
		defer wg.Done()

		_, err := svc.Upload(ctx, b, captureID, "image/png", bytes.NewReader(secondPNG), int64(len(secondPNG)))
		errCh <- err
	}()

	wg.Wait()
	close(errCh)

	for err := range errCh {
		require.NoError(t, err)
	}

	cap, err := capSvc.Get(ctx, captureID)
	require.NoError(t, err)
	assert.Equal(t, captures.StatusQueued, cap.Status)
	assert.Equal(t, 1, jobCount(t, pool, captureID))

	re := pngBytes(t, 2, 3)
	att, err := svc.Upload(ctx, a, captureID, "image/png", bytes.NewReader(re), int64(len(re)))
	require.NoError(t, err)
	require.NotNil(t, att.Width)
	require.NotNil(t, att.Height)
	assert.Equal(t, 2, *att.Width)
	assert.Equal(t, 3, *att.Height)
	assert.Equal(t, 1, jobCount(t, pool, captureID))
}

func TestUploadStreamsWithSmallBuffer(t *testing.T) {
	const bufSize = 64

	svc, capSvc, _, store := start(t, attachments.Options{CopyBuffer: bufSize, MaxBytes: 1 << 20})
	assert.Equal(t, bufSize, svc.CopyBuffer())

	ctx := context.Background()

	captureID := uuid.New()
	attID := uuid.New()
	_, _, err := capSvc.Create(ctx, captures.CreateInput{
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
	})
	require.NoError(t, err)

	payload := bytes.Repeat([]byte("abcd"), 1024) // 4 KiB, larger than the 64-byte buffer
	require.Greater(t, len(payload), bufSize)
	_, err = svc.Upload(ctx, attID, captureID, "audio/mp4", bytes.NewReader(payload), int64(len(payload)))
	require.NoError(t, err)
	got := readObject(t, store, attID.String())
	assert.Equal(t, payload, got)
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
	_, _, err := capSvc.Create(ctx, captures.CreateInput{
		ID:         resolvedID,
		Source:     "share",
		Body:       "weekend photos",
		CapturedAt: resolved,
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{
			{ID: audioID, Kind: "audio", ContentType: "audio/mp4"},
			{ID: imageID, Kind: "image", ContentType: "image/png"},
		},
	})
	require.NoError(t, err)
	_, err = svc.Upload(ctx, audioID, resolvedID, "audio/mp4", bytes.NewReader([]byte("audio")), 5)
	require.NoError(t, err)
	img := pngBytes(t, 1, 1)
	_, err = svc.Upload(ctx, imageID, resolvedID, "image/png", bytes.NewReader(img), int64(len(img)))
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE captures SET status = 'no_action', resolved_at = $2 WHERE id = $1`, resolvedID, resolved)
	require.NoError(t, err)

	openID := uuid.New()
	openAudio := uuid.New()
	_, _, err = capSvc.Create(ctx, captures.CreateInput{
		ID:         openID,
		Source:     "voice",
		Body:       "still open",
		CapturedAt: resolved,
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID: openAudio, Kind: "audio", ContentType: "audio/mp4",
		}},
	})
	require.NoError(t, err)
	_, err = svc.Upload(ctx, openAudio, openID, "audio/mp4", bytes.NewReader([]byte("open-audio")), int64(len("open-audio")))
	require.NoError(t, err)

	requeuedID := uuid.New()
	requeuedAudio := uuid.New()
	_, _, err = capSvc.Create(ctx, captures.CreateInput{
		ID:         requeuedID,
		Source:     "voice",
		Body:       "try again",
		CapturedAt: resolved,
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID: requeuedAudio, Kind: "audio", ContentType: "audio/mp4",
		}},
	})
	require.NoError(t, err)
	_, err = svc.Upload(ctx, requeuedAudio, requeuedID, "audio/mp4", bytes.NewReader([]byte("requeue-audio")), int64(len("requeue-audio")))
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE captures SET status = 'no_action', resolved_at = $2 WHERE id = $1`, requeuedID, resolved)
	require.NoError(t, err)
	require.NoError(t, capSvc.Requeue(ctx, requeuedID, "retry"))

	clock = resolved.Add(7 * 24 * time.Hour)

	require.NoError(t, svc.Purge(ctx))
	require.NoError(t, svc.Purge(ctx))

	assertPurged(t, pool, store, audioID, true)
	assertPurged(t, pool, store, imageID, false)
	assertPurged(t, pool, store, openAudio, false)
	assertPurged(t, pool, store, requeuedAudio, false)

	_, _, err = svc.Open(ctx, audioID)
	require.ErrorIs(t, err, attachments.ErrNotFound)
}

func start(t *testing.T, opt attachments.Options) (*attachments.Service, *captures.Service, *pgxpool.Pool, *attachments.S3Store) {
	t.Helper()
	pool := testdb.Open(t)
	capSvc := captures.New(pool, nil)
	workers := jobs.NewWorkers()
	captures.AddWorker(workers)
	client, err := jobs.New(pool, workers, jobs.Options{})
	require.NoError(t, err)
	capSvc.SetJobs(client)

	store := attachments.NewTestStore(t)
	if opt.Store == nil {
		opt.Store = store
	}

	if opt.MaxBytes == 0 {
		opt.MaxBytes = 1 << 20
	}

	svc, err := attachments.New(pool, capSvc, opt)
	require.NoError(t, err)

	return svc, capSvc, pool, store
}

func createPhoto(t *testing.T, capSvc *captures.Service, captureID, attID uuid.UUID) {
	t.Helper()

	_, _, err := capSvc.Create(context.Background(), captures.CreateInput{
		ID:         captureID,
		Source:     "photo",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Attachments: []captures.Attachment{{
			ID: attID, Kind: "image", ContentType: "image/png",
		}},
	})
	require.NoError(t, err)
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, w, h))

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func jobCount(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) int {
	t.Helper()

	var n int
	require.NoError(t, pool.QueryRow(context.Background(), `
		SELECT count(*) FROM river.river_job WHERE args->>'capture_id' = $1
	`, id.String()).Scan(&n))

	return n
}

func assertPurged(t *testing.T, pool *pgxpool.Pool, store *attachments.S3Store, id uuid.UUID, want bool) {
	t.Helper()

	var purged *time.Time
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT purged_at FROM attachments WHERE id = $1`, id).Scan(&purged))

	present := objectPresent(t, store, id.String())
	if want {
		assert.NotNilf(t, purged, "%s", id)
		assert.Falsef(t, present, "%s", id)

		return
	}

	assert.Nilf(t, purged, "%s", id)
	assert.Truef(t, present, "%s", id)
}

func objectPresent(t *testing.T, store *attachments.S3Store, key string) bool {
	t.Helper()

	body, err := store.Get(context.Background(), key)
	if err != nil {
		require.ErrorIs(t, err, attachments.ErrNotFound)
		return false
	}

	assert.NoError(t, body.Close())

	return true
}

func readObject(t *testing.T, store *attachments.S3Store, key string) []byte {
	t.Helper()

	body, err := store.Get(context.Background(), key)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, body.Close())
	})

	got, err := io.ReadAll(body)
	require.NoError(t, err)

	return got
}

func TestOpenMissing(t *testing.T) {
	svc, _, _, _ := start(t, attachments.Options{})
	_, _, err := svc.Open(context.Background(), uuid.New())
	require.ErrorIs(t, err, attachments.ErrNotFound)
}
