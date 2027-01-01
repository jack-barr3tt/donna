package threads

// Status is a thread lifecycle state.
type Status string

const (
	StatusReceived            Status = "received"
	StatusAwaitingTranscript  Status = "awaiting_transcript"
	StatusAwaitingAttachments Status = "awaiting_attachments"
	StatusQueued              Status = "queued"
	StatusThinking            Status = "thinking"
	StatusClarifying          Status = "clarifying"
	StatusAwaitingApproval    Status = "awaiting_approval"
	StatusExecuting           Status = "executing"
	StatusPaused              Status = "paused"
	StatusActioned            Status = "actioned"
	StatusNoAction            Status = "no_action"
	StatusFailed              Status = "failed"
	StatusDismissed           Status = "dismissed"
)

// AllStatuses is every thread status.
var AllStatuses = []Status{
	StatusReceived,
	StatusAwaitingTranscript,
	StatusAwaitingAttachments,
	StatusQueued,
	StatusThinking,
	StatusClarifying,
	StatusAwaitingApproval,
	StatusExecuting,
	StatusPaused,
	StatusActioned,
	StatusNoAction,
	StatusFailed,
	StatusDismissed,
}

// ValidStatus reports whether s is a known thread status.
func ValidStatus(s string) bool {
	for _, status := range AllStatuses {
		if string(status) == s {
			return true
		}
	}

	return false
}

// Final reports whether entering s sets resolved_at.
func (s Status) Final() bool {
	switch s {
	case StatusActioned, StatusNoAction, StatusDismissed:
		return true
	default:
		return false
	}
}

type transitionKind int

const (
	kindNormal transitionKind = iota
	kindDismiss
	kindReply
)

func legalTransition(from, to Status, kind transitionKind) bool {
	if kind == kindReply {
		return to == StatusQueued || to == StatusAwaitingAttachments
	}

	if kind == kindDismiss {
		return to == StatusDismissed && !from.Final() && from != StatusExecuting
	}

	switch from {
	case StatusReceived:
		return to == StatusAwaitingTranscript || to == StatusAwaitingAttachments || to == StatusQueued
	case StatusAwaitingTranscript, StatusAwaitingAttachments:
		return to == StatusQueued
	case StatusQueued:
		return to == StatusThinking || to == StatusPaused
	case StatusThinking:
		return to == StatusClarifying || to == StatusAwaitingApproval || to == StatusExecuting || to == StatusActioned || to == StatusNoAction || to == StatusFailed
	case StatusClarifying:
		return to == StatusQueued
	case StatusAwaitingApproval:
		return to == StatusExecuting || to == StatusQueued
	case StatusExecuting:
		return to == StatusQueued
	case StatusPaused:
		return to == StatusQueued
	case StatusFailed:
		return to == StatusQueued
	default:
		return false
	}
}
