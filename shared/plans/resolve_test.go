package plans_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/threads"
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
		wantCap     threads.Status
	}{
		{
			name:    "all auto",
			trust:   "trusted",
			trigger: "thread",
			rules:   map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Bea"}`), Summary: "Add Bea"},
			},
			wantStatus: []string{"approved", "approved"},
			wantBy:     []string{"rule", "rule"},
			wantCap:    threads.StatusExecuting,
		},
		{
			name:    "mixed",
			trust:   "trusted",
			trigger: "thread",
			rules:   map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
				{Server: testserver.ServerName, Tool: testserver.ToolRemove, Arguments: json.RawMessage(`{"name":"Bea"}`), Summary: "Remove Bea"},
			},
			wantStatus: []string{"approved", "proposed"},
			wantBy:     []string{"rule", ""},
			wantCap:    threads.StatusAwaitingApproval,
		},
		{
			name:    "all manual",
			trust:   "trusted",
			trigger: "thread",
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    threads.StatusAwaitingApproval,
		},
		{
			name:    "tainted by thread",
			trust:   "untrusted",
			trigger: "thread",
			rules:   map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    threads.StatusAwaitingApproval,
		},
		{
			name:     "tainted by result",
			trust:    "trusted",
			trigger:  "thread",
			taintRun: true,
			rules:    map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    threads.StatusAwaitingApproval,
		},
		{
			name:        "tainted parent",
			trust:       "trusted",
			trigger:     "thread",
			parentTaint: true,
			rules:       map[string]string{testserver.ToolAdd: "auto"},
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"proposed"},
			wantBy:     []string{""},
			wantCap:    threads.StatusAwaitingApproval,
		},
		{
			name:    "pure only",
			trust:   "trusted",
			trigger: "thread",
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolSearch, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Look up Ada"},
			},
			wantStatus: []string{"approved"},
			wantBy:     []string{"rule"},
			wantCap:    threads.StatusExecuting,
		},
		{
			name:    "pure and impure",
			trust:   "trusted",
			trigger: "thread",
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolSearch, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Look up Ada"},
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"approved", "proposed"},
			wantBy:     []string{"rule", ""},
			wantCap:    threads.StatusAwaitingApproval,
		},
		{
			name:    "pure stays auto when tainted",
			trust:   "untrusted",
			trigger: "thread",
			calls: []plans.ProposedCall{
				{Server: testserver.ServerName, Tool: testserver.ToolSearch, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Look up Ada"},
				{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			},
			wantStatus: []string{"approved", "proposed"},
			wantBy:     []string{"rule", ""},
			wantCap:    threads.StatusAwaitingApproval,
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
			wantCap:    threads.StatusAwaitingApproval,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := startPlans(t, testserver.New())
			ctx := context.Background()
			st := store.New(env.pool)

			for tool, mode := range tc.rules {
				require.NoError(t, st.SetToolServerToolApproval(ctx, testserver.ServerName, tool, mode))
			}

			id, runID := seedTriaging(t, env, tc.trust, tc.trigger, tc.taintRun, tc.parentTaint, tc.unknown)

			var messageID uuid.UUID
			require.NoError(t, env.pool.QueryRow(ctx, `SELECT message_id FROM agent_runs WHERE id = $1`, runID).Scan(&messageID))

			err := st.WithTx(ctx, func(st *store.Store) error {
				awaiting, err := env.plans.Using(st).StorePlan(ctx, runID, messageID, id, "Do the work", tc.calls)
				if err != nil {
					return err
				}

				if awaiting {
					return env.threads.Using(st).Transition(ctx, id, threads.StatusAwaitingApproval, nil)
				}

				return nil
			})
			require.NoError(t, err)

			if tc.wantCap == threads.StatusExecuting {
				env.waitPlan(t, id, "finished")
			}

			cap, err := env.threads.Get(ctx, id)
			require.NoError(t, err)

			if tc.wantCap != threads.StatusExecuting {
				assert.Equal(t, tc.wantCap, cap.Status)
			}

			rounds, err := env.plans.RoundsByThread(ctx, id)
			require.NoError(t, err)
			require.NotEmpty(t, rounds)
			round := rounds[len(rounds)-1]
			require.NotNil(t, round.Plan)
			require.Len(t, round.Calls, len(tc.wantStatus))

			for i, call := range round.Calls {
				if tc.wantCap == threads.StatusExecuting {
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
	require.NoError(t, store.New(env.pool).SetToolServerToolApproval(ctx, testserver.ServerName, testserver.ToolAdd, "auto"))

	id, runID := seedTriaging(t, env, "trusted", "thread", false, false, false)

	var messageID uuid.UUID
	require.NoError(t, env.pool.QueryRow(ctx, `SELECT message_id FROM agent_runs WHERE id = $1`, runID).Scan(&messageID))

	var awaiting bool

	err := store.New(env.pool).WithTx(ctx, func(st *store.Store) error {
		var err error

		awaiting, err = env.plans.Using(st).StorePlan(ctx, runID, messageID, id, "Add and remove", []plans.ProposedCall{
			{Server: testserver.ServerName, Tool: testserver.ToolAdd, Arguments: json.RawMessage(`{"name":"Ada"}`), Summary: "Add Ada"},
			{Server: testserver.ServerName, Tool: testserver.ToolRemove, Arguments: json.RawMessage(`{"name":"Bea"}`), Summary: "Remove Bea"},
		})
		if err != nil {
			return err
		}

		if !awaiting {
			return nil
		}

		return env.threads.Using(st).Transition(ctx, id, threads.StatusAwaitingApproval, nil)
	})
	require.NoError(t, err)
	require.True(t, awaiting)

	rounds, err := env.plans.RoundsByThread(ctx, id)
	require.NoError(t, err)
	require.Len(t, rounds[0].Calls, 2)
	assert.Equal(t, "approved", rounds[0].Calls[0].Status)
	assert.Equal(t, "proposed", rounds[0].Calls[1].Status)
	assert.Empty(t, env.pond.Ducks())

	env.decide(t, rounds[0].Calls[0].ID, false, "keep Ada out")
	cap, err := env.threads.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, threads.StatusAwaitingApproval, cap.Status)
	assert.Empty(t, env.pond.Ducks())

	env.decide(t, rounds[0].Calls[1].ID, false, "leave Bea")
	env.waitStatus(t, id, threads.StatusQueued)
	assert.Empty(t, env.pond.Ducks())
}

func seedTriaging(t *testing.T, env *planEnv, trust, trigger string, taintRun, parentTaint, unknown bool) (uuid.UUID, uuid.UUID) {
	t.Helper()

	ctx := context.Background()
	id := uuid.New()
	_, _, err := env.threads.Create(ctx, threads.CreateInput{
		ID: id, Source: "text", Body: "add ducks", CapturedAt: time.Now(), CapturedTZ: "Europe/London", Trust: trust,
	})
	require.NoError(t, err)

	if parentTaint {
		parentID := uuid.New()
		_, _, err := env.threads.Create(ctx, threads.CreateInput{
			ID: parentID, Source: "text", Body: "untrusted parent", CapturedAt: time.Now(), CapturedTZ: "Europe/London", Trust: "untrusted",
		})
		require.NoError(t, err)
		_, err = env.pool.Exec(ctx, `UPDATE threads SET parent_thread_id = $2 WHERE id = $1`, id, parentID)
		require.NoError(t, err)
	}

	_, err = env.pool.Exec(ctx, `UPDATE threads SET status = 'thinking' WHERE id = $1`, id)
	require.NoError(t, err)

	if taintRun {
		taintMsg := uuid.New()
		_, err = env.pool.Exec(ctx, `
			INSERT INTO messages (id, thread_id, role, body, created_at, seq)
			VALUES ($1, $2, 'agent', 'Looked around', now(), nextval('sync_seq'))
		`, taintMsg, id)
		require.NoError(t, err)
		_, err = env.pool.Exec(ctx, `
			INSERT INTO agent_runs (id, thread_id, message_id, round, trigger, tainted, outcome, summary)
			VALUES ($1, $2, $3, 1, 'thread', true, 'done', 'Looked around')
		`, uuid.New(), id, taintMsg)
		require.NoError(t, err)
	}

	if unknown {
		prevRun := uuid.New()
		prevMsg := uuid.New()
		_, err = env.pool.Exec(ctx, `
			INSERT INTO messages (id, thread_id, role, body, created_at, seq)
			VALUES ($1, $2, 'agent', 'Add Ada', now(), nextval('sync_seq'))
		`, prevMsg, id)
		require.NoError(t, err)
		_, err = env.pool.Exec(ctx, `
			INSERT INTO agent_runs (id, thread_id, message_id, round, trigger, outcome, summary)
			VALUES ($1, $2, $3, 1, 'thread', 'plan', 'Add Ada')
		`, prevRun, id, prevMsg)
		require.NoError(t, err)

		planID := uuid.New()
		_, err = env.pool.Exec(ctx, `
			INSERT INTO plans (id, run_id, message_id, thread_id, summary, status)
			VALUES ($1, $2, $3, $4, 'Add Ada', 'finished')
		`, planID, prevRun, prevMsg, id)
		require.NoError(t, err)
		_, err = env.pool.Exec(ctx, `
			INSERT INTO tool_calls (id, run_id, plan_id, thread_id, position, server, tool, arguments, summary, status)
			VALUES ($1, $2, $3, $4, 0, $5, $6, '{"name":"Ada"}', 'Add Ada', 'unknown')
		`, uuid.New(), prevRun, planID, id, testserver.ServerName, testserver.ToolAdd)
		require.NoError(t, err)
	}

	runID := uuid.New()
	messageID := uuid.New()
	round := 1

	if taintRun || unknown {
		round = 2
	}

	_, err = env.pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'agent', 'Do the work', now(), nextval('sync_seq'))
	`, messageID, id)
	require.NoError(t, err)
	_, err = env.pool.Exec(ctx, `
		INSERT INTO agent_runs (id, thread_id, message_id, round, trigger, outcome, summary)
		VALUES ($1, $2, $3, $4, $5, 'plan', 'Do the work')
	`, runID, id, messageID, round, trigger)
	require.NoError(t, err)

	return id, runID
}
