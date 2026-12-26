package tools

import (
	"bytes"
	"encoding/json"
)

// SameJSON reports whether a and b hold the same JSON value, ignoring key order
// and whitespace. Input that is not valid JSON is compared as trimmed bytes.
func SameJSON(a, b json.RawMessage) bool {
	var left, right any
	if json.Unmarshal(a, &left) != nil || json.Unmarshal(b, &right) != nil {
		return bytes.Equal(bytes.TrimSpace(a), bytes.TrimSpace(b))
	}

	leftJSON, err1 := json.Marshal(left)

	rightJSON, err2 := json.Marshal(right)
	if err1 != nil || err2 != nil {
		return false
	}

	return bytes.Equal(leftJSON, rightJSON)
}
