package api

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/jack-barr3tt/donna/backend/robotapi"
)

type operation struct {
	method string
	path   string
	public bool
	robot  bool
}

var (
	loadOnce sync.Once
	ops      []operation
	loadErr  error
)

func load() {
	loadOnce.Do(func() {
		appDoc, err := GetSpec()
		if err != nil {
			loadErr = fmt.Errorf("load openapi spec: %w", err)
			return
		}

		appendOps(appDoc, false)

		robotDoc, err := robotapi.GetSpec()
		if err != nil {
			loadErr = fmt.Errorf("load robot openapi spec: %w", err)
			return
		}

		appendOps(robotDoc, true)
	})

	if loadErr != nil {
		panic(loadErr)
	}
}

func appendOps(doc *openapi3.T, robot bool) {
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			ops = append(ops, operation{
				method: method,
				path:   path,
				public: isPublic(doc, op),
				robot:  robot,
			})
		}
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

// RobotAPIPath reports whether path is a robot API route.
func RobotAPIPath(path string) bool {
	load()

	for _, op := range ops {
		if op.robot && matchPath(op.path, path) {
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
