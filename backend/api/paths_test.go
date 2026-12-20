package api

import (
	"net/http"
	"testing"
)

func TestRequiresAuthFromSpec(t *testing.T) {
	if RequiresAuth(http.MethodGet, "/health") {
		t.Fatal("GET /health should be public")
	}
	if RequiresAuth(http.MethodHead, "/health") {
		t.Fatal("HEAD /health should be public")
	}
	if !RequiresAuth(http.MethodGet, "/sync/pull") {
		t.Fatal("GET /sync/pull should require auth")
	}
	if !RequiresAuth(http.MethodPost, "/captures") {
		t.Fatal("POST /captures should require auth")
	}
	if !RequiresAuth(http.MethodGet, "/captures") {
		t.Fatal("GET /captures should require auth")
	}
	if !RequiresAuth(http.MethodGet, "/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8") {
		t.Fatal("GET /captures/{id} should require auth")
	}
	if !RequiresAuth(http.MethodGet, "/river") {
		t.Fatal("GET /river should require auth")
	}
	if !RequiresAuth(http.MethodGet, "/unknown") {
		t.Fatal("unknown paths should require auth")
	}
}

func TestAPIPathFromSpec(t *testing.T) {
	cases := map[string]bool{
		"/health":   true,
		"/captures": true,
		"/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8":       true,
		"/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8/retry": true,
		"/sync/pull": true,
		"/attachments/6ba7b810-9dad-11d1-80b4-00c04fd430c8": true,
		"/devices":       true,
		"/river":         true,
		"/river/jobs":    true,
		"/settings":      false,
		"/inbox":         false,
		"/assets/app.js": false,
	}
	for path, want := range cases {
		if got := APIPath(path); got != want {
			t.Errorf("APIPath(%q) = %v, want %v", path, got, want)
		}
	}
}
