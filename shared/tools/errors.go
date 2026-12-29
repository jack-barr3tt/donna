package tools

import (
	"errors"
	"fmt"
)

// Access is whether a tool only reads or also changes something.
type Access string

const (
	AccessPure   Access = "pure"
	AccessImpure Access = "impure"
)

// Trust is trusted or untrusted.
type Trust string

const (
	TrustTrusted   Trust = "trusted"
	TrustUntrusted Trust = "untrusted"
)

// FailureKind is why an Executor call did not succeed.
type FailureKind string

const (
	// FailureTool means the tool reported an error.
	FailureTool FailureKind = "tool"
	// FailureNeverSent means the call was not sent.
	FailureNeverSent FailureKind = "never_sent"
	// FailureUnknown means the call was sent and the outcome is unknown.
	FailureUnknown FailureKind = "unknown"
)

var (
	// ErrImpure is returned by Reader when the tool is impure.
	ErrImpure = errors.New("tool is impure")
	// ErrUnknownTool is returned when the tool is not listed on a healthy server.
	ErrUnknownTool = errors.New("unknown tool")
	// ErrServerDown is returned when the server is not healthy.
	ErrServerDown = errors.New("tool server is down")
	// ErrUnavailable is returned when one or more MCP servers are not healthy.
	ErrUnavailable = errors.New("mcp server unavailable")
)

// CallError is an Executor failure. Kind distinguishes a tool error, a call
// that was never sent, and an unknown outcome after sending.
type CallError struct {
	Kind FailureKind
	Err  error
}

func (e *CallError) Error() string {
	if e == nil {
		return ""
	}

	if e.Err == nil {
		return string(e.Kind)
	}

	return fmt.Sprintf("%s: %v", e.Kind, e.Err)
}

func (e *CallError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

// Is reports whether target is a CallError with the same kind, or the wrapped error.
func (e *CallError) Is(target error) bool {
	if e == nil {
		return false
	}

	var other *CallError
	if errors.As(target, &other) {
		return e.Kind == other.Kind
	}

	return errors.Is(e.Err, target)
}
