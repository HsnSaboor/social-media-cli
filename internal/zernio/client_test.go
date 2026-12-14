package zernio

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestDoSendsAuthAndQuery(t *testing.T) {
	var gotPath, gotQuery, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL + "/v2", APIKey: "sk_test"}
	resp, err := c.Do(context.Background(), http.MethodGet, "/posts", url.Values{"limit": {"5"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v2/posts" || gotQuery != "limit=5" || gotAuth != "Bearer sk_test" {
		t.Fatalf("path=%q query=%q auth=%q", gotPath, gotQuery, gotAuth)
	}
	if string(resp.Body) != `{"ok":true}` {
		t.Fatalf("body = %s", resp.Body)
	}
}

func TestDoRetries429(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":"rate_limited","message":"slow down"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"p1"}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, APIKey: "k", Backoff: time.Millisecond, MaxRetries: 2}
	if _, err := c.Do(context.Background(), http.MethodGet, "/posts", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("calls = %d, want 2", n)
	}
}

func TestDoNoRetryOn400(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"invalid_field","message":"bad field","requestId":"req_1"}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, APIKey: "k", Backoff: time.Millisecond, MaxRetries: 3}
	_, err := c.Do(context.Background(), http.MethodGet, "/posts", nil, nil, nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	ze, ok := AsError(err)
	if !ok || ze.Code != "invalid_field" || ze.RequestID != "req_1" || ze.Message != "bad field" {
		t.Fatalf("error = %+v", ze)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestDoParsesV1FlatError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid key","type":"auth","code":"invalid_api_key"}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, MaxRetries: -1}
	_, err := c.Do(context.Background(), http.MethodGet, "/x", nil, nil, nil)
	ze, ok := AsError(err)
	if !ok || ze.Message != "invalid key" || ze.Code != "invalid_api_key" || !ze.IsAuth() {
		t.Fatalf("error = %+v", ze)
	}
}

func TestDoNetworkError(t *testing.T) {
	c := &Client{BaseURL: "http://127.0.0.1:1", MaxRetries: -1, HTTP: &http.Client{Timeout: 200 * time.Millisecond}}
	_, err := c.Do(context.Background(), http.MethodGet, "/x", nil, nil, nil)
	ze, ok := AsError(err)
	if !ok || !ze.IsNetwork() {
		t.Fatalf("error = %+v", err)
	}
}

func TestDoAddsIdempotencyKeyOnPost(t *testing.T) {
	var key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key = r.Header.Get("Idempotency-Key")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL}
	if _, err := c.Do(context.Background(), http.MethodPost, "/posts", nil, map[string]string{"a": "b"}, nil); err != nil {
		t.Fatal(err)
	}
	if len(key) != 36 {
		t.Fatalf("Idempotency-Key = %q, want a UUID", key)
	}
}

func TestPaginate(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("cursor") == "" {
			_, _ = w.Write([]byte(`{"data":[{"id":"1"}],"pagination":{"nextCursor":"c2","hasMore":true}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"2"}],"pagination":{"nextCursor":"","hasMore":false}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL}
	var ids []string
	err := c.Paginate(context.Background(), "/accounts", nil, func(raw json.RawMessage) error {
		var env struct {
			Data []struct{ ID string }
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return err
		}
		for _, d := range env.Data {
			ids = append(ids, d.ID)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(ids) != 2 || ids[0] != "1" || ids[1] != "2" {
		t.Fatalf("calls=%d ids=%v", calls, ids)
	}
}

func TestUploadMedia(t *testing.T) {
	var putAuth string
	var completed bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/media/uploads":
			_, _ = w.Write([]byte(`{"uploadId":"u1","uploadUrl":"` + "http://" + r.Host + `/put","url":"https://cdn/x.mp4"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/put":
			putAuth = r.Header.Get("Authorization")
			body, _ := io.ReadAll(r.Body)
			if string(body) != "video-bytes" {
				t.Errorf("put body = %q", body)
			}
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/media/uploads/u1/complete":
			completed = true
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	file := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(file, []byte("video-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := &Client{BaseURL: srv.URL, APIKey: "k"}
	up, err := c.UploadMedia(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	if up.UploadID != "u1" || up.URL != "https://cdn/x.mp4" || !completed {
		t.Fatalf("upload = %+v completed=%v", up, completed)
	}
	if putAuth != "" {
		t.Fatalf("presigned PUT must not send Authorization, got %q", putAuth)
	}
}

func TestNextCursor(t *testing.T) {
	cursor, more := NextCursor(json.RawMessage(`{"pagination":{"nextCursor":"abc","hasMore":true}}`))
	if cursor != "abc" || !more {
		t.Fatalf("got %q %v", cursor, more)
	}
	if _, more := NextCursor(json.RawMessage(`{}`)); more {
		t.Fatal("hasMore should be false for an empty envelope")
	}
}

func TestGuessContentType(t *testing.T) {
	if got := guessContentType(".mp4"); got != "video/mp4" {
		t.Fatalf("got %q", got)
	}
	if got := guessContentType(".unknown"); got != "application/octet-stream" {
		t.Fatalf("got %q", got)
	}
}

var _ = errors.Is
