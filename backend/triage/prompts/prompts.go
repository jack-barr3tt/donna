// Package prompts renders embedded triage templates (spec §8.12).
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

// TriageData is the typed input for triage.tmpl. Ticket 016 fills Schema,
// Lookups and Actions from the registry.
type TriageData struct {
	Schema  string
	Lookups string
	Actions string
}

// RepairData is the typed input for repair.tmpl.
type RepairData struct {
	Errors string
	Plan   string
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

// Render executes the named template (triage, repair, or a file name) with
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
