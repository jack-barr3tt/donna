// Package prompts renders embedded agent templates (spec §8.12).
package prompts

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"
	"text/template"
	"text/template/parse"
)

//go:embed *.tmpl
var files embed.FS

// Tool is one tool listed in the agent prompt.
type Tool struct {
	Server      string
	Name        string
	Access      string
	Trust       string
	Description string
	Note        string
	Schema      string
}

// AgentData is the typed input for agent.tmpl.
type AgentData struct {
	Schema string
	Tools  []Tool
}

// RepairData is the typed input for repair.tmpl.
type RepairData struct {
	Errors string
	Turn   string
}

// ThreadData is the typed input for thread.tmpl.
type ThreadData struct {
	Capture CaptureData
	Parent  *CaptureData
	Trigger string
	Tainted bool
	Pinned  []PinnedData
	Rounds  []RoundData
	Undo    *UndoData
}

// UndoData is the completed call an undo round should reverse.
type UndoData struct {
	Server    string
	Tool      string
	Summary   string
	Arguments string
	Result    string
	Error     string
}

// PinnedData is one pinned memory in the thread.
type PinnedData struct {
	Subject     string
	Content     string
	Unconfirmed bool
}

// CaptureData is one capture as capture.tmpl writes it.
type CaptureData struct {
	Parent    bool
	Clock     string
	Source    string
	Trust     string
	Body      string
	Untrusted bool
	Notes     []string
	Questions []QuestionData
	Metadata  string
	Images      []ImageData
	Attachments []AttachmentData
	Rounds      []RoundData
}

// AttachmentData is one capture attachment ID the agent can pass to a file argument.
type AttachmentData struct {
	ID          string
	Kind        string
	ContentType string
	Purged      bool
}

// ImageData is one capture image as capture.tmpl writes it.
type ImageData struct {
	Index     int
	ID        string
	TakenAt   string
	PlaceName string
	Locality  string
	Seen      bool
}

// RoundData is one earlier round as round.tmpl writes it.
type RoundData struct {
	Round     int
	Trigger   string
	Outcome   string
	Summary   string
	PureCalls []PureCallData
	Plan      *PlanData
	Questions []QuestionData
}

// QuestionData is one clarification as round.tmpl writes it.
type QuestionData struct {
	Prompt string
	Kind   string
	Status string
	Answer string
}

// PureCallData is one earlier pure call, without its result.
type PureCallData struct {
	Server    string
	Tool      string
	Arguments string
}

// PlanData is a stored plan on an earlier round.
type PlanData struct {
	Summary string
	Status  string
	Calls   []PlanCallData
}

// PlanCallData is one impure call on an earlier plan.
type PlanCallData struct {
	Server       string
	Tool         string
	Status       string
	Summary      string
	Arguments    string
	Result       string
	Error        string
	RejectReason string
}

// ResultsData is the typed input for results.tmpl.
type ResultsData struct {
	Calls []ResultData
}

// ResultData is one pure call result.
type ResultData struct {
	Server    string
	Tool      string
	Text      string
	Untrusted bool
}

var (
	loadOnce sync.Once
	loaded   *template.Template
	sources  map[string]string
	loadErr  error
)

func load() (*template.Template, map[string]string, error) {
	loadOnce.Do(func() {
		sources = make(map[string]string)

		err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if d.IsDir() || !strings.HasSuffix(path, ".tmpl") {
				return nil
			}

			b, err := files.ReadFile(path)
			if err != nil {
				return err
			}

			sources[path] = string(b)

			return nil
		})
		if err != nil {
			loadErr = fmt.Errorf("read templates: %w", err)
			return
		}

		tmpl := template.New("").Option("missingkey=error")

		for file, body := range sources {
			name := strings.TrimSuffix(file, ".tmpl")
			if _, err := tmpl.New(name).Parse(body); err != nil {
				loadErr = fmt.Errorf("parse %s: %w", file, err)
				return
			}
		}

		loaded = tmpl
	})

	return loaded, sources, loadErr
}

// Render executes the named template (agent, repair, thread, results, or a file name) with
// data. version is the SHA-256 of the template sources the prompt uses,
// including partials, not of the rendered output.
func Render(name string, data any) (text, version string, err error) {
	tmpl, src, err := load()
	if err != nil {
		return "", "", err
	}

	key := templateName(name)
	if tmpl.Lookup(key) == nil {
		return "", "", fmt.Errorf("unknown template %q", name)
	}

	var b strings.Builder
	if err := tmpl.ExecuteTemplate(&b, key, data); err != nil {
		return "", "", fmt.Errorf("render %s: %w", key, err)
	}

	return b.String(), versionOf(tmpl, src, key), nil
}

// Version is the SHA-256 of the named templates and any partials they include.
func Version(names ...string) (string, error) {
	tmpl, src, err := load()
	if err != nil {
		return "", err
	}

	seen := map[string]bool{}

	var all []string

	for _, name := range names {
		key := templateName(name)
		if tmpl.Lookup(key) == nil {
			return "", fmt.Errorf("unknown template %q", name)
		}

		for _, dep := range dependencies(tmpl, key) {
			if seen[dep] {
				continue
			}

			seen[dep] = true
			all = append(all, dep)
		}
	}

	sort.Strings(all)

	h := sha256.New()
	for _, name := range all {
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write([]byte(src[name+".tmpl"]))
		h.Write([]byte{0})
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func templateName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".tmpl")

	return name
}

func versionOf(tmpl *template.Template, src map[string]string, root string) string {
	names := dependencies(tmpl, root)
	sort.Strings(names)

	h := sha256.New()
	for _, name := range names {
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write([]byte(src[name+".tmpl"]))
		h.Write([]byte{0})
	}

	return hex.EncodeToString(h.Sum(nil))
}

func dependencies(tmpl *template.Template, root string) []string {
	seen := map[string]bool{}

	var walkName func(string)

	walkName = func(name string) {
		if seen[name] {
			return
		}

		seen[name] = true

		t := tmpl.Lookup(name)
		if t == nil || t.Root == nil {
			return
		}

		walkNode(t.Root, walkName)
	}
	walkName(root)

	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}

	return out
}

func walkNode(node parse.Node, visit func(string)) {
	if node == nil {
		return
	}

	switch n := node.(type) {
	case *parse.ListNode:
		if n == nil {
			return
		}

		for _, c := range n.Nodes {
			walkNode(c, visit)
		}
	case *parse.TemplateNode:
		visit(n.Name)
		walkNode(n.Pipe, visit)
	case *parse.IfNode:
		walkNode(n.Pipe, visit)
		walkNode(n.List, visit)
		walkNode(n.ElseList, visit)
	case *parse.RangeNode:
		walkNode(n.Pipe, visit)
		walkNode(n.List, visit)
		walkNode(n.ElseList, visit)
	case *parse.WithNode:
		walkNode(n.Pipe, visit)
		walkNode(n.List, visit)
		walkNode(n.ElseList, visit)
	case *parse.ActionNode:
		walkNode(n.Pipe, visit)
	case *parse.PipeNode:
		if n == nil {
			return
		}

		for _, c := range n.Cmds {
			walkNode(c, visit)
		}
	case *parse.CommandNode:
		for _, a := range n.Args {
			walkNode(a, visit)
		}
	}
}
