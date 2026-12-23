package captures

// Status is a capture lifecycle state (spec §5.2).
type Status string

const (
	StatusReceived            Status = "received"
	StatusAwaitingTranscript  Status = "awaiting_transcript"
	StatusAwaitingAttachments Status = "awaiting_attachments"
	StatusQueued              Status = "queued"
	StatusTriaging            Status = "triaging"
	StatusClarifying          Status = "clarifying"
	StatusAwaitingApproval    Status = "awaiting_approval"
	StatusExecuting           Status = "executing"
	StatusPaused              Status = "paused"
	StatusActioned            Status = "actioned"
	StatusNoAction            Status = "no_action"
	StatusFailed              Status = "failed"
	StatusDismissed           Status = "dismissed"
)

// AllStatuses is every capture status in §5.2.
var AllStatuses = []Status{
	StatusReceived,
	StatusAwaitingTranscript,
	StatusAwaitingAttachments,
	StatusQueued,
	StatusTriaging,
	StatusClarifying,
	StatusAwaitingApproval,
	StatusExecuting,
	StatusPaused,
	StatusActioned,
	StatusNoAction,
	StatusFailed,
	StatusDismissed,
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
	kindRequeue
)

func legalTransition(from, to Status, kind transitionKind) bool {
	if kind == kindRequeue {
		return to == StatusQueued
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
		return to == StatusTriaging || to == StatusPaused
	case StatusTriaging:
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
