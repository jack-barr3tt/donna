package js_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jack-barr3tt/donna/backend/servers/js"
)

func TestAllowMarksToolsPure(t *testing.T) {
	allow := js.Allow()
	assert.Equal(t, "pure", allow[js.ToolPackages].Access)
	assert.Equal(t, "auto", allow[js.ToolPackages].Approval)
	assert.Equal(t, "pure", allow[js.ToolRun].Access)
	assert.Equal(t, "auto", allow[js.ToolRun].Approval)
}
