package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestThreadUnattended(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		th   Thread
		want bool
	}{
		{
			name: "scratchpad text",
			th:   Thread{Source: "text"},
			want: true,
		},
		{
			name: "chats metadata",
			th: Thread{
				Metadata: map[string]any{threadMetadataUI: "chat"},
			},
			want: false,
		},
		{
			name: "reply trigger",
			th:   Thread{Trigger: "reply"},
			want: false,
		},
		{
			name: "answer trigger",
			th:   Thread{Trigger: "answer"},
			want: false,
		},
		{
			name: "earlier reply",
			th: Thread{
				Messages: []Message{{Role: "agent", Trigger: "reply"}},
			},
			want: false,
		},
		{
			name: "earlier questions",
			th: Thread{
				Messages: []Message{{
					Role:      "agent",
					Trigger:   "thread",
					Questions: []Question{{Prompt: "When?"}},
				}},
			},
			want: false,
		},
		{
			name: "plan_finished only",
			th: Thread{
				Messages: []Message{{Role: "agent", Trigger: "plan_finished"}},
			},
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, threadUnattended(tc.th))
		})
	}
}
