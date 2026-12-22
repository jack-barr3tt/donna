package prompts_test

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/triage/prompts"
)

var update = flag.Bool("update", false, "rewrite golden prompt files")

func TestRenderGolden(t *testing.T) {
	triageText, _, err := prompts.Render("triage", prompts.TriageData{
		Schema:  `{"type":"object"}`,
		Lookups: "(none enabled)",
		Actions: "none: take no action",
	})
	require.NoError(t, err)
	assertGolden(t, "triage.golden", triageText)

	repairText, _, err := prompts.Render("repair", prompts.RepairData{
		Errors: "actions[0].type is not enabled",
		Plan:   `{"summary":"example"}`,
	})
	require.NoError(t, err)
	assertGolden(t, "repair.golden", repairText)
}

func TestVersionIgnoresDataAndTracksSources(t *testing.T) {
	dataA := prompts.TriageData{Schema: "a", Lookups: "a", Actions: "a"}
	dataB := prompts.TriageData{Schema: "b", Lookups: "b", Actions: "b"}

	_, v1, err := prompts.Render("triage", dataA)
	require.NoError(t, err)
	_, v2, err := prompts.Render("triage", dataB)
	require.NoError(t, err)
	assert.Equal(t, v1, v2)
	assert.Len(t, v1, 64)

	_, repairVersion, err := prompts.Render("repair", prompts.RepairData{Errors: "e", Plan: "p"})
	require.NoError(t, err)
	assert.NotEqual(t, v1, repairVersion)

	triageSrc, err := os.ReadFile("triage.tmpl")
	require.NoError(t, err)

	assert.Equal(t, hashSources(map[string]string{
		"triage": string(triageSrc),
	}), v1)

	changedMain := hashSources(map[string]string{
		"triage": string(triageSrc) + "\n",
	})
	assert.NotEqual(t, v1, changedMain)
}

func TestMissingFieldFails(t *testing.T) {
	_, _, err := prompts.Render("triage", struct{ Schema string }{Schema: "x"})
	require.Error(t, err)

	_, _, err = prompts.Render("repair", map[string]string{"Errors": "e"})
	require.Error(t, err)
}

func TestUnknownTemplate(t *testing.T) {
	_, _, err := prompts.Render("missing", prompts.RepairData{})
	require.Error(t, err)
}

func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), got)
}

func hashSources(src map[string]string) string {
	names := make([]string, 0, len(src))
	for name := range src {
		names = append(names, name)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write([]byte(src[name]))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
