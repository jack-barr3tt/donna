package api

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"
)

type operation struct {
	method  string
	path    string
	id      string
	summary string
	public  bool
}

// GrantableOperation is an authenticated operation a robot JWT may be allowed to call.
type GrantableOperation struct {
	ID      string
	Method  string
	Path    string
	Summary string
}

var (
	loadOnce sync.Once
	ops      []operation
	loadErr  error
)

func load() {
	loadOnce.Do(func() {
		doc, err := GetSpec()
		if err != nil {
			loadErr = fmt.Errorf("load openapi spec: %w", err)
			return
		}

		for path, item := range doc.Paths.Map() {
			for method, op := range item.Operations() {
				ops = append(ops, operation{
					method:  method,
					path:    path,
					id:      op.OperationID,
					summary: op.Summary,
					public:  isPublic(doc, op),
				})
			}
		}
	})

	if loadErr != nil {
		panic(loadErr)
	}
}

func isPublic(doc *openapi3.T, op *openapi3.Operation) bool {
	security := doc.Security
	if op.Security != nil {
		security = *op.Security
	}

	return len(security) == 0
}

// APIPath reports whether path is an OpenAPI route or the River UI.
func APIPath(path string) bool {
	load()

	if path == "/river" || strings.HasPrefix(path, "/river/") {
		return true
	}

	for _, op := range ops {
		if matchPath(op.path, path) {
			return true
		}
	}

	return false
}

// RequiresAuth reports whether method and path need an access JWT.
// CORS preflight is handled by the auth middleware. HEAD uses the GET rule
// when the spec does not define HEAD. Unknown paths require auth.
func RequiresAuth(method, path string) bool {
	load()

	if path == "/river" || strings.HasPrefix(path, "/river/") {
		return true
	}

	if method == http.MethodHead {
		if op, ok := find(http.MethodHead, path); ok {
			return !op.public
		}

		method = http.MethodGet
	}

	if op, ok := find(method, path); ok {
		return !op.public
	}

	return true
}

// OperationID returns the OpenAPI operation ID for method and path.
// HEAD uses the GET operation when the spec does not define HEAD.
func OperationID(method, path string) string {
	load()

	if method == http.MethodHead {
		if op, ok := find(http.MethodHead, path); ok {
			return op.id
		}

		method = http.MethodGet
	}

	if op, ok := find(method, path); ok {
		return op.id
	}

	return ""
}

// GrantableOperations returns authenticated operations a robot may be allowed to call.
func GrantableOperations() []GrantableOperation {
	load()

	out := make([]GrantableOperation, 0, len(ops))
	for _, op := range ops {
		if op.public || op.id == "" {
			continue
		}

		out = append(out, GrantableOperation{
			ID:      op.id,
			Method:  op.method,
			Path:    op.path,
			Summary: op.summary,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}

		return out[i].Method < out[j].Method
	})

	return out
}

// GrantableOperationID reports whether id is an authenticated operation ID.
func GrantableOperationID(id string) bool {
	for _, op := range GrantableOperations() {
		if op.ID == id {
			return true
		}
	}

	return false
}

func find(method, path string) (operation, bool) {
	for _, op := range ops {
		if op.method == method && matchPath(op.path, path) {
			return op, true
		}
	}

	return operation{}, false
}

func matchPath(template, path string) bool {
	if template == path {
		return true
	}

	tmpl := splitPath(template)

	got := splitPath(path)
	if len(tmpl) != len(got) {
		return false
	}

	for i, part := range tmpl {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			if got[i] == "" {
				return false
			}

			continue
		}

		if part != got[i] {
			return false
		}
	}

	return true
}

func splitPath(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}

	return strings.Split(path, "/")
}
