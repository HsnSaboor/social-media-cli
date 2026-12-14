package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/HsnSaboor/social-media-cli/internal/config"
	"github.com/HsnSaboor/social-media-cli/internal/drafts"
)

const testPassword = "test-password"

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	store, err := drafts.Open(filepath.Join(dir, "drafts"), filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	cfg := &config.File{
		DefaultProfile: "default",
		DraftsDir:      filepath.Join(dir, "drafts"),
		WorkerURL:      config.DefaultWorkerURL,
		Profiles:       map[string]config.Profile{},
		Server:         config.Server{Listen: "127.0.0.1:0"},
	}
	s := New(Config{
		Listen:   "127.0.0.1:0",
		Password: testPassword,
		Config:   cfg,
		Drafts:   store,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func call(t *testing.T, ts *httptest.Server, method, path string, body any, auth bool) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth {
		req.Header.Set("Authorization", "Bearer "+testPassword)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res, data
}

func TestHealthIsPublic(t *testing.T) {
	ts := newTestServer(t)
	res, body := call(t, ts, http.MethodGet, "/health", nil, false)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %s", res.StatusCode, body)
	}
}

func TestOpenAPIIsValidJSON(t *testing.T) {
	ts := newTestServer(t)
	res, body := call(t, ts, http.MethodGet, "/openapi.json", nil, false)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("openapi is not JSON: %v", err)
	}
	if doc["openapi"] == nil {
		t.Fatalf("missing openapi field: %s", body)
	}
}

func TestAuthRequired(t *testing.T) {
	ts := newTestServer(t)
	if res, _ := call(t, ts, http.MethodGet, "/v1/drafts", nil, false); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", res.StatusCode)
	}
	if res, _ := call(t, ts, http.MethodGet, "/v1/drafts", nil, true); res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
}

func TestDraftLifecycle(t *testing.T) {
	ts := newTestServer(t)
	res, body := call(t, ts, http.MethodPost, "/v1/drafts", map[string]any{"title": "t", "body": "b"}, true)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d: %s", res.StatusCode, body)
	}
	var env struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.Data.ID == "" {
		t.Fatalf("no draft id in %s (%v)", body, err)
	}
	id := env.Data.ID

	res, body = call(t, ts, http.MethodPatch, "/v1/drafts/"+id, map[string]any{"status": "approved"}, true)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("patch status = %d: %s", res.StatusCode, body)
	}
	var patched struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &patched)
	if patched.Data.Status != "approved" {
		t.Fatalf("status = %q, want approved", patched.Data.Status)
	}

	if res, _ := call(t, ts, http.MethodDelete, "/v1/drafts/"+id, nil, true); res.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d", res.StatusCode)
	}
	if res, _ := call(t, ts, http.MethodGet, "/v1/drafts/"+id, nil, true); res.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete = %d, want 404", res.StatusCode)
	}
}

func TestWrongPasswordIs401(t *testing.T) {
	ts := newTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/drafts", nil)
	req.Header.Set("Authorization", "Bearer nope")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", res.StatusCode)
	}
}
