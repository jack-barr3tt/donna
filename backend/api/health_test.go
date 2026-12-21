package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error {
	return s.err
}

func TestGetHealth(t *testing.T) {
	app := NewApp()
	srv := NewServer(nil, nil, nil, nil)
	srv.SetDatabase(stubPinger{})
	RegisterHandlers(app, srv)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close body: %v", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var health Health
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatal(err)
	}
	if health.Status != "ok" {
		t.Fatalf("status = %q", health.Status)
	}
	if health.Database != "ok" {
		t.Fatalf("database = %q", health.Database)
	}
	if health.Inference != "ok" {
		t.Fatalf("inference = %q", health.Inference)
	}
	if health.Embedding != "ok" {
		t.Fatalf("embedding = %q", health.Embedding)
	}
}

type stubProbe struct {
	err error
}

func (s stubProbe) Probe(context.Context) error {
	return s.err
}

func TestGetHealthInferenceUnavailable(t *testing.T) {
	app := NewApp()
	srv := NewServer(nil, nil, nil, nil)
	srv.SetDatabase(stubPinger{})
	srv.SetInference(stubProbe{err: errors.New("down")}, stubProbe{})
	RegisterHandlers(app, srv)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close body: %v", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var health Health
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatal(err)
	}
	if health.Status != "degraded" {
		t.Fatalf("status = %q", health.Status)
	}
	if health.Inference != "unavailable" {
		t.Fatalf("inference = %q", health.Inference)
	}
	if health.Embedding != "ok" {
		t.Fatalf("embedding = %q", health.Embedding)
	}
}

func TestGetHealthDatabaseUnreachable(t *testing.T) {
	app := NewApp()
	srv := NewServer(nil, nil, nil, nil)
	srv.SetDatabase(stubPinger{err: errors.New("dial failed")})
	RegisterHandlers(app, srv)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close body: %v", err)
		}
	}()

	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var health Health
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatal(err)
	}
	if health.Status != "degraded" {
		t.Fatalf("status = %q", health.Status)
	}
	if health.Database != "unreachable" {
		t.Fatalf("database = %q", health.Database)
	}
}
