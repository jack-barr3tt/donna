package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/jack-barr3tt/donna/agent/loop"
	"github.com/jack-barr3tt/donna/shared/attachments"
	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/jobs"
	"github.com/jack-barr3tt/donna/shared/media"
	"github.com/jack-barr3tt/donna/shared/plans"
	"github.com/jack-barr3tt/donna/shared/questions"
	"github.com/jack-barr3tt/donna/shared/store"
	"github.com/jack-barr3tt/donna/shared/testdb"
	"github.com/jack-barr3tt/donna/shared/threads"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestAgentPromptListsToolNamesOnly(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Nothing to do.")},
	}

	id := env.createThread(t, "hello")
	env.run(t, id, "thread")

	require.NotEmpty(t, env.chat.Requests)
	system := env.chat.Requests[0].Messages[0].Text
	assert.Contains(t, system, "- pond.ducks_search (pure, trusted)")
	assert.Contains(t, system, "catalogue.describe")
	assert.Contains(t, system, "required argument names")
	assert.NotContains(t, system, "Look up a rubber duck by name.")
	assert.NotContains(t, system, "Toy MCP server for a pond of rubber ducks.")

	for _, tool := range env.cat.Reader().List() {
		var schema struct {
			Required []string `json:"required"`
		}
		require.NoError(t, json.Unmarshal(tool.InputSchema, &schema))

		if len(schema.Required) == 0 {
			continue
		}

		assert.Contains(t, system, "- "+tool.Server+"."+tool.Name+" (")
		assert.Contains(t, system, "required:")

		for _, name := range schema.Required {
			assert.Contains(t, system, name)
		}
	}
}

func TestLoadThreadIncludesParentCallsAndResults(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	ctx := context.Background()

	parentID := env.createThread(t, "add a duck named Ada")
	runID := uuid.New()
	messageID := uuid.New()
	planID := uuid.New()
	callID := uuid.New()
	_, err := env.pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'agent', 'Add Ada', now(), nextval('sync_seq'))
	`, messageID, parentID)
	require.NoError(t, err)
	_, err = env.pool.Exec(ctx, `
		INSERT INTO agent_runs (id, thread_id, message_id, round, trigger, outcome, summary)
		VALUES ($1, $2, $3, 1, 'thread', 'plan', 'Add Ada')
	`, runID, parentID, messageID)
	require.NoError(t, err)
	_, err = env.pool.Exec(ctx, `
		INSERT INTO plans (id, run_id, message_id, thread_id, summary, status)
		VALUES ($1, $2, $3, $4, 'Add Ada', 'finished')
	`, planID, runID, messageID, parentID)
	require.NoError(t, err)
	_, err = env.pool.Exec(ctx, `
		INSERT INTO tool_calls (
			id, run_id, plan_id, thread_id, position, server, tool, arguments, summary, status, result
		) VALUES ($1, $2, $3, $4, 0, 'pond', 'ducks_add', '{"name":"Ada"}', 'Add Ada', 'done', 'duck-ada')
	`, callID, runID, planID, parentID)
	require.NoError(t, err)

	childID := uuid.New()
	_, _, err = env.threads.Create(ctx, threads.CreateInput{
		ID:             childID,
		Source:         "followup",
		Body:           "Check whether Ada is in the pond.",
		CapturedAt:     time.Now(),
		CapturedTZ:     "Europe/London",
		Trust:          "trusted",
		ParentThreadID: &parentID,
	})
	require.NoError(t, err)

	thread, err := env.runner.LoadThread(ctx, childID, "followup")
	require.NoError(t, err)
	require.NotNil(t, thread.Parent)
	require.NotEmpty(t, thread.Parent.Messages)

	var parentCalls []agent.Call
	for _, message := range thread.Parent.Messages {
		parentCalls = append(parentCalls, message.Calls...)
	}

	require.Len(t, parentCalls, 1)
	assert.Equal(t, "ducks_add", parentCalls[0].Tool)
	assert.Equal(t, "duck-ada", parentCalls[0].Result)
}

func TestVisionOffImageThreadStillHandled(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.vision = false
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Noted the photo from its text.")},
	}

	id := env.createImageThread(t, "good christmas gift idea for priya", map[string]any{
		"images": []any{map[string]any{
			"taken_at":   "2026-12-20T09:14:00Z",
			"place_name": "John Lewis, Manchester",
			"locality":   "Manchester",
		}},
	})
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusNoAction)

	require.NotEmpty(t, env.chat.Requests)
	msg := env.chat.Requests[0].Messages[1]
	assert.Empty(t, imageParts(msg))
	text := messageText(msg)
	assert.Contains(t, text, "The image could not be seen.")
	assert.Contains(t, text, "John Lewis, Manchester")
	assert.Contains(t, text, "Manchester")
	assert.Contains(t, text, "good christmas gift idea for priya")
}

func TestVisionOnSendsImageParts(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.vision = true
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Saw the photo.")},
	}

	id := env.createImageThread(t, "what is this", nil)
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusNoAction)

	require.NotEmpty(t, env.chat.Requests)
	msg := env.chat.Requests[0].Messages[1]
	parts := imageParts(msg)
	require.Len(t, parts, 1)
	assert.True(t, strings.HasPrefix(parts[0], "data:image/jpeg;base64,"))
	assert.Contains(t, messageText(msg), "Shown below.")
}

func TestPurePlanThenImpurePlan(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Look up Ada", testserver.ToolSearch, `{"name":"Ada"}`, "Look up Ada")},
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
	}
	id := env.createThread(t, "add a duck named Ada")
	env.run(t, id, "thread")
	env.executeApproved(t, id)
	env.run(t, id, "plan_finished")
	env.assertStatus(t, id, threads.StatusAwaitingApproval)

	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 2)
	assert.Equal(t, "plan", rounds[0].Run.Outcome)
	require.NotNil(t, rounds[0].Plan)
	require.Len(t, rounds[0].Calls, 1)
	assert.Equal(t, testserver.ToolSearch, rounds[0].Calls[0].Tool)
	assert.Equal(t, "done", rounds[0].Calls[0].Status)
	require.NotNil(t, rounds[0].Calls[0].Result)
	assert.Contains(t, *rounds[0].Calls[0].Result, "found Ada")
	require.NotNil(t, rounds[1].Plan)
	require.Len(t, rounds[1].Calls, 1)
	assert.Equal(t, testserver.ToolAdd, rounds[1].Calls[0].Tool)
	assert.Equal(t, "proposed", rounds[1].Calls[0].Status)
	assert.Empty(t, env.pond.Ducks())
}

func TestLaterRoundCutsEarlierLongResult(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	id := env.createThread(t, "read the notes")
	tail := "TAIL_SHOULD_NOT_REPLAY"
	long := `{"sha":"abc123","content":"` + strings.Repeat("n", 2000) + tail + `"}`
	env.insertDoneCall(t, id, 1, testserver.ToolSearch, `{"name":"Ada"}`, long)
	env.insertDoneCall(t, id, 2, testserver.ToolCount, `{}`, "3 ducks")

	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Used the earlier lookup.")},
	}
	env.run(t, id, "plan_finished")

	require.NotEmpty(t, env.chat.Requests)
	prompt := env.chat.Requests[0].Messages[1].Text
	assert.Contains(t, prompt, "[earlier result cut]")
	assert.Contains(t, prompt, "ids: abc123")
	assert.Contains(t, prompt, "3 ducks")
	assert.NotContains(t, prompt, tail)
	assert.Contains(t, prompt, "You may call this tool again if you need the full payload.")
}

func TestLatestCallRoundKeepsFullResult(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	id := env.createThread(t, "read the notes")
	tail := "TAIL_STILL_NEEDED"
	long := `{"sha":"abc123","content":"` + strings.Repeat("n", 2000) + tail + `"}`
	env.insertDoneCall(t, id, 1, testserver.ToolSearch, `{"name":"Ada"}`, long)

	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Read the notes.")},
	}
	env.run(t, id, "plan_finished")

	require.NotEmpty(t, env.chat.Requests)
	prompt := env.chat.Requests[0].Messages[1].Text
	assert.Contains(t, prompt, tail)
	assert.NotContains(t, prompt, "[earlier result cut]")
}

func TestQuestionsKeepLatestCallResult(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	id := env.createThread(t, "read the notes")
	tail := "TAIL_AFTER_QUESTION"
	long := `{"sha":"abc123","content":"` + strings.Repeat("n", 2000) + tail + `"}`
	env.insertDoneCall(t, id, 1, testserver.ToolSearch, `{"name":"Ada"}`, long)
	env.insertQuestionsRound(t, id, 2, "Which note?")

	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Used the lookup after the answer.")},
	}
	env.run(t, id, "answer")

	require.NotEmpty(t, env.chat.Requests)
	prompt := env.chat.Requests[0].Messages[1].Text
	assert.Contains(t, prompt, tail)
	assert.NotContains(t, prompt, "[earlier result cut]")
}

func TestContextLimitCutsThreadBody(t *testing.T) {
	env := startAgent(t, agent.Limits{ContextMaxTokens: 4000}, 10)
	tail := "BODY_TAIL_SHOULD_DROP"
	id := env.createThread(t, strings.Repeat("mail ", 8000)+tail)
	env.insertDoneCall(t, id, 1, testserver.ToolCount, `{}`, "3 ducks")

	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Read the shortened mail.")},
	}
	env.run(t, id, "plan_finished")

	require.NotEmpty(t, env.chat.Requests)
	system := env.chat.Requests[0].Messages[0].Text
	prompt := env.chat.Requests[0].Messages[1].Text
	assert.LessOrEqual(t, inference.TokenCount(system)+inference.TokenCount(prompt), 4000)
	assert.Contains(t, prompt, "[cut to the context token limit]")
	assert.Contains(t, prompt, "3 ducks")
	assert.NotContains(t, prompt, tail)
}

func TestDescribeResultStaysOnLaterRounds(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	id := env.createThread(t, "look up a duck")
	tail := "DESCRIBE_SCHEMA_TAIL"
	long := `{"tools":[{"server":"pond","tool":"ducks_search","schema":{"description":"` + strings.Repeat("s", 2000) + tail + `"}}]}`
	env.insertDoneCallOn(t, id, 1, "catalogue", "describe", `{"tools":[{"server":"pond","tool":"ducks_search"}]}`, long)
	env.insertDoneCall(t, id, 2, testserver.ToolCount, `{}`, "3 ducks")

	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Already had the schema.")},
	}
	env.run(t, id, "plan_finished")

	require.NotEmpty(t, env.chat.Requests)
	prompt := env.chat.Requests[0].Messages[1].Text
	assert.Contains(t, prompt, tail)
	assert.NotContains(t, prompt, "[earlier result cut]")
}

func TestCutPureCallMayBeRepeated(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	id := env.createThread(t, "read the notes again")
	long := `{"sha":"abc123","content":"` + strings.Repeat("n", 2000) + `"}`
	env.insertDoneCall(t, id, 1, testserver.ToolSearch, `{"name":"Ada"}`, long)
	env.insertDoneCall(t, id, 2, testserver.ToolCount, `{}`, "3 ducks")

	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Look up Ada again", testserver.ToolSearch, `{"name":"Ada"}`, "Look up Ada")},
	}
	env.run(t, id, "plan_finished")

	require.Len(t, env.chat.Requests, 1)
	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 3)
	assert.Equal(t, "plan", rounds[2].Run.Outcome)
	require.Len(t, rounds[2].Calls, 1)
	assert.Equal(t, testserver.ToolSearch, rounds[2].Calls[0].Tool)
}

func TestShortPureCallMayNotBeRepeated(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	id := env.createThread(t, "find Ada")
	env.insertDoneCall(t, id, 1, testserver.ToolSearch, `{"name":"Ada"}`, "found Ada")
	env.insertDoneCall(t, id, 2, testserver.ToolCount, `{}`, "3 ducks")

	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Look up Ada again", testserver.ToolSearch, `{"name":"Ada"}`, "Look up Ada")},
		{Raw: doneTurn("Did not repeat the lookup.")},
	}
	env.run(t, id, "plan_finished")

	require.Len(t, env.chat.Requests, 2)
	assert.Contains(t, env.chat.Requests[1].Messages[len(env.chat.Requests[1].Messages)-1].Text, "repeats a done call")
}

func TestPurePlanThenDone(t *testing.T) {
	env := startAgentJobs(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Look up Ada", testserver.ToolSearch, `{"name":"Ada"}`, "Look up Ada")},
		{Raw: doneTurn("Looked up Ada.")},
	}
	id := env.createThread(t, "find Ada")
	env.waitStatus(t, id, threads.StatusNoAction)

	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 2)
	assert.Equal(t, "done", rounds[1].Run.Outcome)
	assert.Equal(t, "Looked up Ada.", rounds[1].Run.Summary)
	require.Len(t, rounds[0].Calls, 1)
	assert.Equal(t, testserver.ToolSearch, rounds[0].Calls[0].Tool)
	assert.Equal(t, rounds[0].Plan.ID, rounds[0].Calls[0].PlanID)
	assert.Equal(t, "done", rounds[0].Calls[0].Status)
}

func TestInvalidTurnsAreRepairedOnce(t *testing.T) {
	cases := []struct {
		name string
		bad  string
		good string
		want threads.Status
	}{
		{
			name: "plan with unknown tool",
			bad:  planTurn("Search", "missing_tool", `{"name":"Ada"}`, "Look up Ada"),
			good: doneTurn("Looked instead."),
			want: threads.StatusNoAction,
		},
		{
			name: "plan without summary",
			bad:  `{"kind":"plan","calls":[{"server":"pond","tool":"ducks_search","arguments":"{\"name\":\"Ada\"}","summary":"Look up Ada"}],"summary":null,"questions":null}`,
			good: doneTurn("Did not look up."),
			want: threads.StatusNoAction,
		},
		{
			name: "mixed kinds",
			bad:  `{"kind":"done","calls":[{"server":"pond","tool":"ducks_search","arguments":"{}","summary":null}],"summary":"Nope"}`,
			good: doneTurn("Finished."),
			want: threads.StatusNoAction,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := startAgent(t, agent.Limits{}, 10)
			env.chat.Responses = []inference.ChatResponse{{Raw: tc.bad}, {Raw: tc.good}}
			id := env.createThread(t, "check validation")
			env.run(t, id, "thread")
			env.assertStatus(t, id, tc.want)
			require.Len(t, env.chat.Requests, 2)
			assert.Contains(t, env.chat.Requests[1].Messages[len(env.chat.Requests[1].Messages)-1].Text, "Validation errors")
		})
	}
}

func TestSecondInvalidTurnFailsThread(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: `{"kind":"plan"}`},
		{Raw: `{"kind":"plan"}`},
	}
	id := env.createThread(t, "bad output")
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusFailed)
	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	assert.Equal(t, "invalid", rounds[0].Run.Outcome)
}

func TestFailingPureCallContinues(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Count ducks", testserver.ToolCount, `{}`, "Count the ducks")},
		{Raw: doneTurn("The pond is empty.")},
	}
	id := env.createThread(t, "how many ducks")
	env.run(t, id, "thread")
	env.executeApproved(t, id)
	env.run(t, id, "plan_finished")
	env.assertStatus(t, id, threads.StatusNoAction)
	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rounds), 1)
	require.Len(t, rounds[0].Calls, 1)
	require.NotNil(t, rounds[0].Calls[0].Error)
	assert.Contains(t, *rounds[0].Calls[0].Error, "the pond has no ducks")
}

func TestPauseAtRoundLimitAndContinue(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 1)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: `not json`},
		{Raw: `still not json`},
		{Raw: doneTurn("Continued after pause.")},
	}
	id := env.createThread(t, "pause me")
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusFailed)
	_, err := env.threads.Retry(context.Background(), id)
	require.NoError(t, err)
	env.run(t, id, "retry")
	env.assertStatus(t, id, threads.StatusPaused)

	require.NoError(t, env.threads.Reply(context.Background(), id, "keep going"))
	env.run(t, id, "reply")
	env.assertStatus(t, id, threads.StatusNoAction)
	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 2)
	assert.Equal(t, "reply", rounds[1].Run.Trigger)
}

func TestTwoStepPlanUsesReturnedID(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
		{Raw: planTurn("Add Bea", testserver.ToolAdd, `{"name":"Bea-after-duck-1"}`, "Add Bea after duck-1")},
		{Raw: doneTurn("Added both ducks.")},
	}
	id := env.createThread(t, "add Ada then Bea")
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusAwaitingApproval)

	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	env.approveAll(t, rounds[0].Calls)
	env.executeApproved(t, id)
	env.run(t, id, "plan_finished")
	env.assertStatus(t, id, threads.StatusAwaitingApproval)
	rounds, err = env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 2)
	assert.Equal(t, "plan_finished", rounds[1].Run.Trigger)
	require.NotNil(t, rounds[0].Calls[0].Result)
	assert.Contains(t, *rounds[0].Calls[0].Result, "duck-1")
	require.GreaterOrEqual(t, len(env.chat.Requests), 2)
	assert.Contains(t, env.chat.Requests[1].Messages[1].Text, "duck-1")
	assert.Contains(t, string(rounds[1].Calls[0].Arguments), "duck-1")

	env.approveAll(t, rounds[1].Calls)
	env.executeApproved(t, id)
	env.run(t, id, "plan_finished")
	env.assertStatus(t, id, threads.StatusActioned)
	assert.Equal(t, []string{"Ada", "Bea-after-duck-1"}, env.pond.Ducks())
}

func TestUnknownCallIsRenderedAndMayBeRepeated(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
		{Raw: planTurn("Add Ada again", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
		{Raw: doneTurn("Checked the pond.")},
	}
	id := env.createThread(t, "add Ada")
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusAwaitingApproval)

	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)

	callID := rounds[0].Calls[0].ID
	_, err = env.pool.Exec(context.Background(), `
		UPDATE tool_calls SET status = 'unknown', error = 'outcome unknown after a crash' WHERE id = $1
	`, callID)
	require.NoError(t, err)
	_, err = env.pool.Exec(context.Background(), `UPDATE plans SET status = 'finished' WHERE thread_id = $1`, id)
	require.NoError(t, err)
	require.NoError(t, env.threads.Reply(context.Background(), id, ""))

	env.run(t, id, "reply")
	env.assertStatus(t, id, threads.StatusAwaitingApproval)
	rounds, err = env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rounds), 2)
	assert.Contains(t, env.chat.Requests[len(env.chat.Requests)-1].Messages[1].Text, "outcome unknown")
	assert.Equal(t, "proposed", rounds[len(rounds)-1].Calls[0].Status)
}

func TestTwoRoundQuestionsCarryIntoPrompt(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: questionsTurn("Which weekend?", "single_choice")},
		{Raw: planTurn("Add Ada", testserver.ToolAdd, `{"name":"Ada"}`, "Add Ada to the pond")},
	}
	id := env.createThread(t, "visit next weekend")
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusClarifying)

	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 1)
	require.NotEmpty(t, rounds[0].Questions)
	assert.Equal(t, "Which weekend?", rounds[0].Questions[0].Prompt)

	env.answerAll(t, rounds[0].Questions, "the later one")
	env.run(t, id, "answer")
	env.assertStatus(t, id, threads.StatusAwaitingApproval)
	require.GreaterOrEqual(t, len(env.chat.Requests), 2)
	prompt := env.chat.Requests[1].Messages[1].Text
	assert.Contains(t, prompt, "Which weekend?")
	assert.Contains(t, prompt, "the later one")
}

func TestQuestionsAndCallsAreRejected(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: `{"kind":"questions","calls":[{"server":"pond","tool":"ducks_search","arguments":"{}","summary":null}],"summary":null,"questions":[{"id":"q1","prompt":"Which?","kind":"free_text","options":null}]}`},
		{Raw: doneTurn("Stopped.")},
	}
	id := env.createThread(t, "mixed turn")
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusNoAction)
	require.Len(t, env.chat.Requests, 2)
	assert.Contains(t, env.chat.Requests[1].Messages[len(env.chat.Requests[1].Messages)-1].Text, "questions cannot include calls")
}

func TestUntrustedResultTaintsThread(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: planTurn("Check sightings", testserver.ToolSighting, `{"name":"Ada"}`, "Check duck sightings")},
		{Raw: doneTurn("Heard a sighting.")},
	}
	id := env.createThread(t, "any duck sightings?")
	env.run(t, id, "thread")
	env.executeApproved(t, id)
	env.run(t, id, "plan_finished")
	env.assertStatus(t, id, threads.StatusNoAction)
	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(rounds), 1)
	assert.True(t, rounds[0].Run.Tainted)

	tainted, err := env.plans.EffectiveTaint(context.Background(), id)
	require.NoError(t, err)
	assert.True(t, tainted)
}

func TestReplyRunsAnotherRound(t *testing.T) {
	env := startAgent(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Nothing to do.")},
		{Raw: doneTurn("Still nothing to do.")},
	}
	id := env.createThread(t, "call the dentist")
	env.run(t, id, "thread")
	env.assertStatus(t, id, threads.StatusNoAction)

	require.NoError(t, env.threads.Reply(context.Background(), id, "look again"))
	env.run(t, id, "reply")
	env.assertStatus(t, id, threads.StatusNoAction)

	rounds, err := env.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rounds, 2)
	assert.Equal(t, "reply", rounds[1].Run.Trigger)
}

func TestAgentSnoozesOnRateLimit(t *testing.T) {
	env := startAgentJobs(t, agent.Limits{}, 10)
	env.chat.ProbeErr = nil
	env.chat.Responses = []inference.ChatResponse{{
		Err: fmt.Errorf("chat completions: OpenAI API error: 429 Too Many Requests: %w", inference.ErrUnavailable),
	}}

	id := env.createThread(t, "call the dentist")
	deadline := time.Now().Add(10 * time.Second)

	for {
		var (
			state   string
			attempt int
		)

		err := env.pool.QueryRow(context.Background(), `SELECT state, attempt FROM river.river_job WHERE kind = 'agent' AND args->>'thread_id' = $1 ORDER BY id DESC LIMIT 1`, id.String()).Scan(&state, &attempt)
		require.NoError(t, err)

		if state == "scheduled" {
			assert.Equal(t, 0, attempt)

			cap, err := env.threads.Get(context.Background(), id)
			require.NoError(t, err)
			assert.Equal(t, threads.StatusThinking, cap.Status)

			return
		}

		require.NotEqual(t, "retryable", state)
		require.NotEqual(t, "discarded", state)
		require.NotEqual(t, "completed", state)

		if time.Now().After(deadline) {
			t.Fatalf("job state = %s, want scheduled", state)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

func TestAgentSnoozesWhenChatUnavailable(t *testing.T) {
	env := startAgentJobs(t, agent.Limits{}, 10)
	env.chat.ProbeErr = fmt.Errorf("%w: down", inference.ErrUnavailable)

	id := env.createThread(t, "call the dentist")
	deadline := time.Now().Add(10 * time.Second)

	for {
		var (
			state   string
			attempt int
		)

		err := env.pool.QueryRow(context.Background(), `SELECT state, attempt FROM river.river_job WHERE kind = 'agent' AND args->>'thread_id' = $1`, id.String()).Scan(&state, &attempt)
		require.NoError(t, err)

		if state == "scheduled" {
			assert.Equal(t, 0, attempt)

			cap, err := env.threads.Get(context.Background(), id)
			require.NoError(t, err)
			assert.Equal(t, threads.StatusQueued, cap.Status)

			return
		}

		require.NotEqual(t, "retryable", state)
		require.NotEqual(t, "discarded", state)
		require.NotEqual(t, "completed", state)

		if time.Now().After(deadline) {
			t.Fatalf("job state = %s, want scheduled", state)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

func TestAgentWaitsWhenMCPUnavailable(t *testing.T) {
	env := startAgentJobs(t, agent.Limits{}, 10)
	env.chat.Responses = []inference.ChatResponse{
		{Raw: doneTurn("Nothing to do.")},
	}

	serverURL := env.httpSrv.URL
	env.httpSrv.Close()
	require.Eventually(t, func() bool {
		return env.cat.Ready() != nil
	}, 3*time.Second, 20*time.Millisecond)
	require.Eventually(t, func() bool {
		return queuePaused(t, env.pool, jobs.QueueAgent)
	}, 3*time.Second, 20*time.Millisecond)

	id := env.createThread(t, "call the dentist")

	time.Sleep(300 * time.Millisecond)

	cap, err := env.threads.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, threads.StatusQueued, cap.Status)

	var state string

	err = env.pool.QueryRow(context.Background(), `SELECT state FROM river.river_job WHERE kind = 'agent' AND args->>'thread_id' = $1`, id.String()).Scan(&state)
	require.NoError(t, err)
	assert.Equal(t, "available", state)

	recovered := httptest.NewUnstartedServer(env.pond.Handler())
	require.NoError(t, recovered.Listener.Close())
	recovered.Listener = listenSame(t, serverURL)
	recovered.Start()
	t.Cleanup(recovered.Close)

	require.Eventually(t, func() bool {
		got, err := env.threads.Get(context.Background(), id)
		return err == nil && got.Status == threads.StatusNoAction
	}, 10*time.Second, 50*time.Millisecond)
}

func queuePaused(t *testing.T, pool *pgxpool.Pool, queue string) bool {
	t.Helper()

	var paused bool

	err := pool.QueryRow(context.Background(), `SELECT paused_at IS NOT NULL FROM river.river_queue WHERE name = $1`, queue).Scan(&paused)
	if err != nil {
		return false
	}

	return paused
}

type agentEnv struct {
	pool        *pgxpool.Pool
	threads     *threads.Service
	plans       *plans.Service
	questions   *questions.Service
	attachments *attachments.Service
	chat        *inference.FakeChat
	pond        *testserver.Server
	cat         *tools.Catalogue
	httpSrv     *httptest.Server
	runner      *agent.Runner
	vision      bool
}

func (e *agentEnv) approveAll(t *testing.T, calls []plans.Call) {
	t.Helper()

	for _, call := range calls {
		require.NoError(t, e.plans.Approve(context.Background(), call.ID))
	}
}

func startAgent(t *testing.T, limits agent.Limits, maxRounds int) *agentEnv {
	t.Helper()
	return startAgentEnv(t, limits, maxRounds, false)
}

func startAgentJobs(t *testing.T, limits agent.Limits, maxRounds int) *agentEnv {
	t.Helper()
	return startAgentEnv(t, limits, maxRounds, true)
}

func startAgentEnv(t *testing.T, limits agent.Limits, maxRounds int, startJobs bool) *agentEnv {
	t.Helper()
	pool := testdb.Open(t)
	ctx := context.Background()
	svc := threads.New(pool, nil)
	planSvc := plans.New(pool, svc)
	clarifySvc := questions.New(pool, svc)
	planSvc.SetQuestions(clarifySvc)

	attSvc, err := attachments.New(pool, svc, attachments.Options{
		Store:    attachments.NewTestStore(t),
		MaxBytes: 1 << 20,
	})
	require.NoError(t, err)

	chat := &inference.FakeChat{}
	pond := testserver.New()
	httpSrv := httptest.NewServer(pond.Handler())
	t.Cleanup(httpSrv.Close)

	cat := tools.New(tools.Options{ResultMaxTokens: 2000, ReconnectEvery: 50 * time.Millisecond})
	allow := ownAllow(testserver.AllowList())
	allow[testserver.ToolPhoto] = tools.Allow{Access: "impure", Approval: "manual"}
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  testserver.ServerName,
		URL:   httpSrv.URL,
		Trust: "trusted",
		Note:  testserver.ServerNote,
		Tools: allow,
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })
	planSvc.SetCatalogue(cat)

	env := &agentEnv{
		pool: pool, threads: svc, plans: planSvc, questions: clarifySvc,
		attachments: attSvc, chat: chat, pond: pond, cat: cat, httpSrv: httpSrv,
	}
	runner := agent.New(agent.Options{
		Threads:     svc,
		Plans:       planSvc,
		Questions:   clarifySvc,
		Attachments: attSvc,
		Images:      media.NewCache(1024),
		Vision:      func() bool { return env.vision },
		Store:       store.New(pool),
		Reader:      cat.Reader(),
		Chat:        func() inference.Chat { return chat },
		Model:       func() string { return "fake-model" },
		Limits:      limits,
		MaxRounds:   maxRounds,
	})
	workers := jobs.NewWorkers()
	opt := jobs.Options{}

	if startJobs {
		agent.AddWorker(workers, runner, func() inference.Chat { return chat }, func() string { return "fake-model" })
		plans.AddWorker(workers, planSvc)

		opt.FetchPollInterval = 100 * time.Millisecond
	}

	client, err := jobs.New(pool, workers, opt)
	require.NoError(t, err)
	svc.SetJobs(client)
	planSvc.SetJobs(client)
	planSvc.SetExecutor(cat.Executor())

	if startJobs {
		require.NoError(t, client.Start(ctx))
		require.NoError(t, jobs.SyncQueue(ctx, client, jobs.QueueAgent, cat.Ready))
		require.NoError(t, jobs.SyncQueue(ctx, client, jobs.QueueExecute, cat.Ready))
		jobs.HoldQueue(ctx, client, jobs.QueueAgent, 50*time.Millisecond, cat.Ready)
		jobs.HoldQueue(ctx, client, jobs.QueueExecute, 50*time.Millisecond, cat.Ready)
		t.Cleanup(func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			assert.NoError(t, client.Stop(stopCtx))
		})
	}

	env.runner = runner

	return env
}

func (e *agentEnv) run(t *testing.T, id uuid.UUID, trigger string) {
	t.Helper()
	require.NoError(t, e.runner.Run(context.Background(), id, trigger))
}

func (e *agentEnv) executeApproved(t *testing.T, id uuid.UUID) {
	t.Helper()

	rounds, err := e.plans.RoundsByThread(context.Background(), id)
	require.NoError(t, err)
	require.NotEmpty(t, rounds)

	for _, call := range rounds[len(rounds)-1].Calls {
		if call.Status != "approved" {
			continue
		}

		require.NoError(t, e.plans.ExecuteCall(context.Background(), call.ID))
	}
}

func (e *agentEnv) assertStatus(t *testing.T, id uuid.UUID, want threads.Status) {
	t.Helper()

	cap, err := e.threads.Get(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, want, cap.Status)
}

func listenSame(t *testing.T, rawURL string) net.Listener {
	t.Helper()

	u, err := url.Parse(rawURL)
	require.NoError(t, err)
	ln, err := net.Listen("tcp", u.Host)
	require.NoError(t, err, "listen %s", u.Host)

	return ln
}

func ownAllow(in map[string]testserver.Allow) map[string]tools.Allow {
	out := make(map[string]tools.Allow, len(in))
	for name, allow := range in {
		out[name] = tools.Allow{Access: allow.Access, Approval: allow.Approval}
	}

	return out
}

func planTurn(summary, tool, args, callSummary string) string {
	return fmt.Sprintf(`{"kind":"plan","calls":[{"server":"pond","tool":%q,"arguments":%q,"summary":%q}],"summary":%q}`, tool, args, callSummary, summary)
}

func doneTurn(summary string) string {
	return fmt.Sprintf(`{"kind":"done","calls":null,"summary":%q,"questions":null}`, summary)
}

func questionsTurn(prompt, kind string) string {
	options := "null"
	if kind == "single_choice" || kind == "multi_choice" {
		options = `[{"id":"this","label":"This weekend","url":null},{"id":"next","label":"Next weekend","url":null}]`
	}

	return fmt.Sprintf(`{"kind":"questions","calls":null,"summary":null,"questions":[{"id":"q1","prompt":%q,"kind":%q,"options":%s}]}`, prompt, kind, options)
}

func (e *agentEnv) insertDoneCall(t *testing.T, threadID uuid.UUID, round int, tool, args, result string) {
	t.Helper()
	e.insertDoneCallOn(t, threadID, round, testserver.ServerName, tool, args, result)
}

func (e *agentEnv) insertDoneCallOn(t *testing.T, threadID uuid.UUID, round int, server, tool, args, result string) {
	t.Helper()

	ctx := context.Background()
	runID := uuid.New()
	messageID := uuid.New()
	planID := uuid.New()
	callID := uuid.New()
	_, err := e.pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'agent', 'Looked it up', now(), nextval('sync_seq'))
	`, messageID, threadID)
	require.NoError(t, err)
	_, err = e.pool.Exec(ctx, `
		INSERT INTO agent_runs (id, thread_id, message_id, round, trigger, outcome, summary)
		VALUES ($1, $2, $3, $4, 'thread', 'plan', 'Looked it up')
	`, runID, threadID, messageID, round)
	require.NoError(t, err)
	_, err = e.pool.Exec(ctx, `
		INSERT INTO plans (id, run_id, message_id, thread_id, summary, status)
		VALUES ($1, $2, $3, $4, 'Looked it up', 'finished')
	`, planID, runID, messageID, threadID)
	require.NoError(t, err)
	_, err = e.pool.Exec(ctx, `
		INSERT INTO tool_calls (
			id, run_id, plan_id, thread_id, position, server, tool, arguments, summary, status, result
		) VALUES ($1, $2, $3, $4, 0, $5, $6, $7, $8, 'done', $9)
	`, callID, runID, planID, threadID, server, tool, args, tool, result)
	require.NoError(t, err)
}

func (e *agentEnv) insertQuestionsRound(t *testing.T, threadID uuid.UUID, round int, prompt string) {
	t.Helper()

	ctx := context.Background()
	runID := uuid.New()
	messageID := uuid.New()
	_, err := e.pool.Exec(ctx, `
		INSERT INTO messages (id, thread_id, role, body, created_at, seq)
		VALUES ($1, $2, 'agent', '', now(), nextval('sync_seq'))
	`, messageID, threadID)
	require.NoError(t, err)
	_, err = e.pool.Exec(ctx, `
		INSERT INTO agent_runs (id, thread_id, message_id, round, trigger, outcome, summary)
		VALUES ($1, $2, $3, $4, 'thread', 'questions', '')
	`, runID, threadID, messageID, round)
	require.NoError(t, err)
	_, err = e.pool.Exec(ctx, `
		INSERT INTO questions (id, run_id, message_id, thread_id, position, prompt, kind, status)
		VALUES ($1, $2, $3, $4, 0, $5, 'free_text', 'answered')
	`, uuid.New(), runID, messageID, threadID, prompt)
	require.NoError(t, err)
}

func (e *agentEnv) createThread(t *testing.T, body string) uuid.UUID {
	t.Helper()

	id := uuid.New()
	_, _, err := e.threads.Create(context.Background(), threads.CreateInput{
		ID:         id,
		Source:     "text",
		Body:       body,
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
	})
	require.NoError(t, err)

	return id
}

func (e *agentEnv) createImageThread(t *testing.T, body string, metadata map[string]any) uuid.UUID {
	t.Helper()

	id := uuid.New()
	attID := uuid.New()
	_, _, err := e.threads.Create(context.Background(), threads.CreateInput{
		ID:         id,
		Source:     "photo",
		Body:       body,
		CapturedAt: time.Now(),
		CapturedTZ: "Europe/London",
		Metadata:   metadata,
		Attachments: []threads.Attachment{{
			ID: attID, Kind: "image", ContentType: "image/png",
		}},
	})
	require.NoError(t, err)

	pngBytes := testPNG(t)
	_, err = e.attachments.Upload(context.Background(), attID, id, "image/png", bytes.NewReader(pngBytes), int64(len(pngBytes)))
	require.NoError(t, err)

	return id
}

func testPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))

	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}

func messageText(msg inference.Message) string {
	if len(msg.Parts) == 0 {
		return msg.Text
	}

	var b strings.Builder

	for _, part := range msg.Parts {
		if part.Type != "image_url" {
			b.WriteString(part.Text)
		}
	}

	return b.String()
}

func imageParts(msg inference.Message) []string {
	var out []string

	for _, part := range msg.Parts {
		if part.Type == "image_url" {
			out = append(out, part.ImageURL)
		}
	}

	return out
}

func (e *agentEnv) answerAll(t *testing.T, asked []questions.Question, text string) {
	t.Helper()

	for _, question := range asked {
		require.NoError(t, e.questions.Answer(context.Background(), questions.AnswerInput{
			ID:         uuid.New(),
			QuestionID: question.ID,
			Text:       text,
			AnsweredAt: time.Now().UTC(),
		}))
	}
}

func (e *agentEnv) waitStatus(t *testing.T, id uuid.UUID, want threads.Status) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		cap, err := e.threads.Get(context.Background(), id)
		require.NoError(t, err)

		if cap.Status == want {
			return
		}

		if cap.Status == threads.StatusFailed && want != threads.StatusFailed {
			t.Fatalf("thread failed: %v", cap.StatusReason)
		}

		if time.Now().After(deadline) {
			t.Fatalf("status = %s, want %s", cap.Status, want)
		}

		time.Sleep(50 * time.Millisecond)
	}
}
