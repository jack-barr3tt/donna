package plans_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/memory"
)

func TestLoadThreadIncludesPinnedMemoriesWithinBudget(t *testing.T) {
	env := startPlans(t, nil)
	mem := memory.New(env.pool, memory.Options{TopK: 15, PinnedTokenBudget: 20})
	env.plans.SetMemory(mem)

	ctx := context.Background()

	first, err := mem.Create(ctx, memory.CreateInput{
		Subject: "Home", Content: "Lives in Manchester.", Confirmed: true,
	})
	require.NoError(t, err)
	_, err = mem.Pin(ctx, first.ID, true, time.Now().UTC())
	require.NoError(t, err)

	second, err := mem.Create(ctx, memory.CreateInput{
		Subject: "Tea", Content: "Drinks a large pot of tea every morning before work.", Confirmed: true,
	})
	require.NoError(t, err)
	_, err = mem.Pin(ctx, second.ID, true, time.Now().UTC())
	require.NoError(t, err)

	captureID := uuid.New()
	_, _, err = env.captures.Create(ctx, captures.CreateInput{
		ID:         captureID,
		Source:     "text",
		Body:       "what is on today",
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)

	thread, err := env.plans.LoadThread(ctx, captureID, "capture")
	require.NoError(t, err)
	require.Len(t, thread.Pinned, 1)
	assert.Equal(t, first.ID, thread.Pinned[0].ID)
	assert.Equal(t, "Home", thread.Pinned[0].Subject)
}
