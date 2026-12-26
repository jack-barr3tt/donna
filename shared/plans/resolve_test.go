package plans_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/captures"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestPlanResolution(t *testing.T) {
	cases := []struct {
		name        string
		trust       string
		trigger     string
		taintRun    bool
		parentTaint bool
		unknown     bool
		rules       map[string]string
		calls       []plans.ProposedCall
		wantStatus  []string
		wantBy      []string
		wantCap     captures.Status
	}{
		{
			name:    "all auto",
			trust:   "trusted",
			trigger: "capture",
			rules:   map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Bea"}`), Summary: "Add Bea"},
			},
			wantStatus: []string{"approved", "approved"},
			wantBy:     []string{"rule", "rule"},
			wantCap:    captures.StatusExecuting,
		},
		{
			name:    "mixed",
			trust:   "trusted",
			trigger: "capture",
			rules:   map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
				{Server: testserver.ServerName, Tool: testserver.ToolRemove, Arguments: json.RawMessage(`{"name":"Bea"}`), Summary: "Remove Bea"},
			},
			wantStatus: []string{"approved", "proposed"},
			wantBy:     []string{"rule", ""},
			wantCap:    captures.StatusAwaitingApproval,
		},
		{
			name:    "all manual",
			trust:   "trusted",
			trigger: "capture",
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    captures.StatusAwaitingApproval,
		},
		{
			name:    "tainted by capture",
			trust:   "untrusted",
			trigger: "capture",
			rules:   map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    captures.StatusAwaitingApproval,
		},
		{
			name:     "tainted by result",
			trust:    "trusted",
			trigger:  "capture",
			taintRun: true,
			rules:    map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    captures.StatusAwaitingApproval,
		},
		{
			name:        "tainted parent",
			trust:       "trusted",
			trigger:     "capture",
			parentTaint: true,
			rules:       map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    captures.StatusAwaitingApproval,
		},
		{
			name:    "undo",
			trust:   "trusted",
			trigger: "undo",
			rules:   map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    captures.StatusAwaitingApproval,
		},
		{
			name:    "pure only",
			trust:   "trusted",
			trigger: "capture",
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolSearch, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Look up Ada"},
			},
			wantStatus: []string{"approved"},
			wantBy:     []string{"rule"},
			wantCap:    captures.StatusExecuting,
		},
		{
			name:    "pure and impure",
			trust:   "trusted",
			trigger: "capture",
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolSearch, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Look up Ada"},
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"approved", "proposed"},
			wantBy:     []string{"rule", ""},
			wantCap:    captures.StatusAwaitingApproval,
		},
		{
			name:    "pure stays auto when tainted",
			trust:   "untrusted",
			trigger: "capture",
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolSearch, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Look up Ada"},
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"approved", "proposed"},
			wantBy:     []string{"rule", ""},
			wantCap:    captures.StatusAwaitingApproval,
		},
		{
			name:    "repeated unknown",
			trust:   "trusted",
			trigger: "plan_finished",
			unknown: true,
			rules:   map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    captures.StatusAwaitingApproval,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := startPlans(t, testserver.New())
			ctx := context.Background()
			st := store.New(env.pool)

			for tool, mode := range tc.rules {
				require.NoError(t, st.UpsertToolRule(ctx, testserver.ServerName, tool, mode))
			}

			id, runID := seedTriaging(t, env, tc.trust, tc.trigger, tc.taintRun, tc.parentTaint, tc.unknown)

			tx, err := env.pool.Begin(ctx)
			require.NoError(t, err)
			awaiting, err := env.plans.StorePlanTx(ctx, tx, runID, id, "Do the work", tc.trigger, tc.calls)
			require.NoError(t, err)

			if awaiting {
				require.NoError(t, env.captures.TransitionTx(ctx, tx, id, captures.StatusAwaitingApproval, nil))
			}

			require.NoError(t, tx.Commit(ctx))

			if tc.wantCap == captures.StatusExecuting {
				env.waitPlan(t, id, "finished")
			}

			cap, err := env.captures.Get(ctx, id)
			require.NoError(t, err)

			if tc.wantCap != captures.StatusExecuting {
				assert.Equal(t, tc.wantCap, cap.Status)
			}

			rounds, err := env.plans.RoundsByCapture(ctx, id)
			require.NoError(t, err)
			require.NotEmpty(t, rounds)
			plan := rounds[len(rounds)-1].Plan
			require.NotNil(t, plan)
			require.Len(t, plan.Calls, len(tc.wantStatus))

			for i, call := range plan.Calls {
				if tc.wantCap == captures.StatusExecuting {
					assert.Equal(t, "done", call.Status)
					require.NotNil(t, call.DecidedBy)
					assert.Equal(t, "rule", *call.DecidedBy)

					continue
				}

				assert.Equal(t, tc.wantStatus[i], call.Status)

				if tc.wantBy[i] == "" {
					assert.Nil(t, call.DecidedBy)
				} else {
					require.NotNil(t, call.DecidedBy)
					assert.Equal(t, tc.wantBy[i], *call.DecidedBy)
				}
			}
		})
	}
}

func TestMixedPlanWaitsAndAutoCallCanBeRejected(t *testing.T) {
	env := startPlans(t, testserver.New())
	ctx := context.Background()
	require.NoError(t, store.New(env.pool).UpsertToolRule(ctx, testserver.ServerName, testserver.ToolAdd, "auto"))

	id, runID := seedTriaging(t, env, "trusted", "capture", false, false, false)
	tx, err := env.pool.Begin(ctx)
	require.NoError(t, err)
	awaiting, err := env.plans.StorePlanTx(ctx, tx, runID, id, "Add and remove", "capture", []plans.ProposedCall{
		{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
		{Server: testserver.ServerName, Tool: testserver.ToolRemove, Arguments: json.RawMessage(`{"name":"Bea"}`), Summary: "Remove Bea"},
	})
	require.NoError(t, err)
	require.True(t, awaiting)
	require.NoError(t, env.captures.TransitionTx(ctx, tx, id, captures.StatusAwaitingApproval, nil))
	require.NoError(t, tx.Commit(ctx))

	rounds, err := env.plans.RoundsByCapture(ctx, id)
	require.NoError(t, err)
	require.Len(t, rounds[0].Plan.Calls, 2)
	assert.Equal(t, "approved", rounds[0].Plan.Calls[0].Status)
	assert.Equal(t, "proposed", rounds[0].Plan.Calls[1].Status)
	assert.Empty(t, env.pond.Ducks())

	env.decide(t, rounds[0].Plan.Calls[0].ID, false, "keep Ada out")
	cap, err := env.captures.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, captures.StatusAwaitingApproval, cap.Status)
	assert.Empty(t, env.pond.Ducks())

	env.decide(t, rounds[0].Plan.Calls[1].ID, false, "leave Bea")
	env.waitStatus(t, id, captures.StatusQueued)
	assert.Empty(t, env.pond.Ducks())
}

func seedTriaging(t *testing.T, env *planEnv, trust, trigger string, taintRun, parentTaint, unknown bool) (uuid.UUID, uuid.UUID) {
	t.Helper()

	ctx := context.Background()
	id := uuid.New()
	_, _, err := env.captures.Create(ctx, captures.CreateInput{
		ID: id, Source: "text", Body: "add ducks", CapturedAt: time.Now(), CapturedTZ: "Europe/London", Trust: trust,
	})
	require.NoError(t, err)

	if parentTaint {
		parentID := uuid.New()
		_, _, err := env.captures.Create(ctx, captures.CreateInput{
			ID: parentID, Source: "text", Body: "untrusted parent", CapturedAt: time.Now(), CapturedTZ: "Europe/London", Trust: "untrusted",
		})
		require.NoError(t, err)
		_, err = env.pool.Exec(ctx, `UPDATE captures SET parent_capture_id = $2 WHERE id = $1`, id, parentID)
		require.NoError(t, err)
	}

	_, err = env.pool.Exec(ctx, `UPDATE captures SET status = 'triaging' WHERE id = $1`, id)
	require.NoError(t, err)

	if taintRun {
		_, err = env.pool.Exec(ctx, `
			INSERT INTO agent_runs (id, capture_id, round, trigger, tainted, outcome, summary)
			VALUES ($1, $2, 1, 'capture', true, 'done', 'Looked around')
		`, uuid.New(), id)
		require.NoError(t, err)
	}

	if unknown {
		prevRun := uuid.New()
		_, err = env.pool.Exec(ctx, `
			INSERT INTO agent_runs (id, capture_id, round, trigger, outcome, summary)
			VALUES ($1, $2, 1, 'capture', 'plan', 'Add Ada')
		`, prevRun, id)
		require.NoError(t, err)

		planID := uuid.New()
		_, err = env.pool.Exec(ctx, `
			INSERT INTO plans (id, run_id, capture_id, summary, status)
			VALUES ($1, $2, $3, 'Add Ada', 'finished')
		`, planID, prevRun, id)
		require.NoError(t, err)
		_, err = env.pool.Exec(ctx, `
			INSERT INTO tool_calls (id, run_id, plan_id, capture_id, position, server, tool, arguments, summary, status)
			VALUES ($1, $2, $3, $4, 0, $5, $6, '{"name":"Ada"}', 'Add Ada', 'unknown')
		`, uuid.New(), prevRun, planID, id, testserver.ServerName, testserver.ToolAdd)
		require.NoError(t, err)
	}

	runID := uuid.New()
	round := 1

	if taintRun || unknown {
		round = 2
	}

	_, err = env.pool.Exec(ctx, `
		INSERT INTO agent_runs (id, capture_id, round, trigger, outcome, summary)
		VALUES ($1, $2, $3, $4, 'plan', 'Do the work')
	`, runID, id, round, trigger)
	require.NoError(t, err)

	return id, runID
}
