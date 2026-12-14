// Package server exposes the CLI's capabilities over HTTP for n8n and agents.
//
// The service is a thin layer over the same packages the CLI uses: one auth
// surface (a shared password), one JSON envelope, and raw passthrough to
// Zernio wherever a typed endpoint is not worth modelling.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/HsnSaboor/social-media-cli/internal/auth"
	"github.com/HsnSaboor/social-media-cli/internal/config"
	"github.com/HsnSaboor/social-media-cli/internal/drafts"
	"github.com/HsnSaboor/social-media-cli/internal/output"
	"github.com/HsnSaboor/social-media-cli/internal/version"
	"github.com/HsnSaboor/social-media-cli/internal/zernio"
)

const maxRequestBytes = 16 << 20

// Config wires the service dependencies.
type Config struct {
	Listen   string
	Password string
	Profile  string
	Config   *config.File
	Drafts   *drafts.Store
	Logger   *slog.Logger
}

// Server is the HTTP service.
type Server struct {
	cfg   Config
	guard *auth.Guard
	mux   *http.ServeMux
	start time.Time
}

// New builds a server and its routes.
func New(cfg Config) *Server {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	s := &Server{
		cfg:   cfg,
		guard: auth.NewGuard(cfg.Password, 60, 30),
		mux:   http.NewServeMux(),
		start: time.Now(),
	}
	s.routes()
	return s
}

// Handler returns the full middleware chain.
func (s *Server) Handler() http.Handler {
	return s.logRequests(s.mux)
}

// ListenAndServe runs until ctx is cancelled or a signal arrives.
func (s *Server) ListenAndServe(ctx context.Context) error {
	srv := &http.Server{
		Addr:              s.cfg.Listen,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	s.cfg.Logger.Info("smc-serve listening", "addr", s.cfg.Listen)

	select {
	case <-ctx.Done():
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// Run listens until SIGINT/SIGTERM.
func (s *Server) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return s.ListenAndServe(ctx)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /openapi.json", s.handleOpenAPI)
	s.mux.HandleFunc("POST /v1/auth/check", s.protect(s.handleAuthCheck))
	s.mux.HandleFunc("GET /v1/workspaces", s.protect(s.handleWorkspaces))
	s.mux.HandleFunc("GET /v1/accounts", s.protect(s.handleAccounts))
	s.mux.HandleFunc("GET /v1/posts", s.protect(s.handlePostsList))
	s.mux.HandleFunc("POST /v1/posts", s.protect(s.handlePostsCreate))
	s.mux.HandleFunc("GET /v1/posts/{id}", s.protect(s.handlePostsGet))
	s.mux.HandleFunc("DELETE /v1/posts/{id}", s.protect(s.handlePostsDelete))
	s.mux.HandleFunc("POST /v1/posts/{id}/retries", s.protect(s.handlePostsRetry))
	s.mux.HandleFunc("GET /v1/drafts", s.protect(s.handleDraftsList))
	s.mux.HandleFunc("POST /v1/drafts", s.protect(s.handleDraftsCreate))
	s.mux.HandleFunc("GET /v1/drafts/{id}", s.protect(s.handleDraftsGet))
	s.mux.HandleFunc("PATCH /v1/drafts/{id}", s.protect(s.handleDraftsUpdate))
	s.mux.HandleFunc("DELETE /v1/drafts/{id}", s.protect(s.handleDraftsDelete))
}

func (s *Server) protect(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.guard.Check(auth.Bearer(r)); err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="smc"`)
			writeError(w, output.New("auth", err.Error()).Hintf("Send the service password as: Authorization: Bearer <password>"))
			return
		}
		next(w, r)
	}
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.cfg.Logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "duration_ms", time.Since(start).Milliseconds())
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": version.Version,
		"commit":  version.Commit,
		"uptime":  time.Since(s.start).Round(time.Second).String(),
	}, nil)
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(openAPISpec)
}

func (s *Server) handleAuthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "version": version.Version}, nil)
}

func (s *Server) clientFor(profile string) (*zernio.Client, error) {
	name, p := s.cfg.Config.ResolveProfile(profile)
	key, err := s.cfg.Config.APIKey(name, "")
	if err != nil {
		return nil, output.Wrap(err, "auth", "no API key for profile "+name)
	}
	return &zernio.Client{BaseURL: p.BaseURL, APIKey: key}, nil
}

func (s *Server) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	client, err := s.clientFor(r.URL.Query().Get("profile"))
	if err != nil {
		writeError(w, err)
		return
	}
	resp, err := client.Do(r.Context(), http.MethodGet, "/auth/verify", nil, nil, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	writeRaw(w, resp.Body)
}

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	client, err := s.clientFor(r.URL.Query().Get("profile"))
	if err != nil {
		writeError(w, err)
		return
	}
	q := passthroughQuery(r, "profile")
	resp, err := client.Do(r.Context(), http.MethodGet, "/accounts", q, nil, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	writeRaw(w, resp.Body)
}

func (s *Server) handlePostsList(w http.ResponseWriter, r *http.Request) {
	client, err := s.clientFor(r.URL.Query().Get("profile"))
	if err != nil {
		writeError(w, err)
		return
	}
	q := passthroughQuery(r, "profile")
	resp, err := client.Do(r.Context(), http.MethodGet, "/posts", q, nil, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	writeRaw(w, resp.Body)
}

func (s *Server) handlePostsCreate(w http.ResponseWriter, r *http.Request) {
	client, err := s.clientFor(r.URL.Query().Get("profile"))
	if err != nil {
		writeError(w, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		writeError(w, output.Wrap(err, "usage", "cannot read request body"))
		return
	}
	header := http.Header{}
	if v := r.Header.Get("Idempotency-Key"); v != "" {
		header.Set("Idempotency-Key", v)
	}
	resp, err := client.Do(r.Context(), http.MethodPost, "/posts", nil, body, header)
	if err != nil {
		writeError(w, err)
		return
	}
	writeRaw(w, resp.Body)
}

func (s *Server) handlePostsGet(w http.ResponseWriter, r *http.Request) {
	client, err := s.clientFor(r.URL.Query().Get("profile"))
	if err != nil {
		writeError(w, err)
		return
	}
	resp, err := client.Do(r.Context(), http.MethodGet, "/posts/"+r.PathValue("id"), nil, nil, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	writeRaw(w, resp.Body)
}

func (s *Server) handlePostsDelete(w http.ResponseWriter, r *http.Request) {
	client, err := s.clientFor(r.URL.Query().Get("profile"))
	if err != nil {
		writeError(w, err)
		return
	}
	resp, err := client.Do(r.Context(), http.MethodDelete, "/posts/"+r.PathValue("id"), nil, nil, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	writeRaw(w, resp.Body)
}

func (s *Server) handlePostsRetry(w http.ResponseWriter, r *http.Request) {
	client, err := s.clientFor(r.URL.Query().Get("profile"))
	if err != nil {
		writeError(w, err)
		return
	}
	resp, err := client.Do(r.Context(), http.MethodPost, "/posts/"+r.PathValue("id")+"/retries", nil, nil, nil)
	if err != nil {
		writeError(w, err)
		return
	}
	writeRaw(w, resp.Body)
}

func (s *Server) handleDraftsList(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Drafts == nil {
		writeError(w, output.New("server", "drafts store not configured"))
		return
	}
	list, err := s.cfg.Drafts.List(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list, nil)
}

func (s *Server) handleDraftsCreate(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Drafts == nil {
		writeError(w, output.New("server", "drafts store not configured"))
		return
	}
	var d drafts.Draft
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes)).Decode(&d); err != nil {
		writeError(w, output.Wrap(err, "usage", "invalid draft JSON"))
		return
	}
	created, err := s.cfg.Drafts.Create(r.Context(), d)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created, nil)
}

func (s *Server) handleDraftsGet(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Drafts == nil {
		writeError(w, output.New("server", "drafts store not configured"))
		return
	}
	d, err := s.cfg.Drafts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d, nil)
}

func (s *Server) handleDraftsUpdate(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Drafts == nil {
		writeError(w, output.New("server", "drafts store not configured"))
		return
	}
	existing, err := s.cfg.Drafts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	patch := struct {
		Title        *string   `json:"title"`
		Body         *string   `json:"body"`
		Status       *string   `json:"status"`
		Platforms    *[]string `json:"platforms"`
		ScheduledFor *string   `json:"scheduled_for"`
		ZernioPostID *string   `json:"zernio_post_id"`
	}{}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes)).Decode(&patch); err != nil {
		writeError(w, output.Wrap(err, "usage", "invalid draft JSON"))
		return
	}
	if patch.Title != nil {
		existing.Title = *patch.Title
	}
	if patch.Body != nil {
		existing.Body = *patch.Body
	}
	if patch.Status != nil {
		existing.Status = *patch.Status
	}
	if patch.Platforms != nil {
		existing.Platforms = *patch.Platforms
	}
	if patch.ScheduledFor != nil {
		existing.ScheduledFor = *patch.ScheduledFor
	}
	if patch.ZernioPostID != nil {
		existing.ZernioPostID = *patch.ZernioPostID
	}
	updated, err := s.cfg.Drafts.Update(r.Context(), existing)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated, nil)
}

func (s *Server) handleDraftsDelete(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Drafts == nil {
		writeError(w, output.New("server", "drafts store not configured"))
		return
	}
	if err := s.cfg.Drafts.Delete(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true}, nil)
}

func passthroughQuery(r *http.Request, drop ...string) map[string][]string {
	values := r.URL.Query()
	for _, key := range drop {
		values.Del(key)
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

func writeJSON(w http.ResponseWriter, status int, data any, err error) {
	env := output.Envelope{OK: err == nil, Data: data, Meta: output.Meta{Version: version.Version}}
	if err != nil {
		env.Error = &output.ErrorBody{Code: "error", Message: err.Error()}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func writeRaw(w http.ResponseWriter, raw json.RawMessage) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if len(raw) == 0 {
		_, _ = w.Write([]byte("{}"))
		return
	}
	_, _ = w.Write(raw)
}

func writeError(w http.ResponseWriter, err error) {
	status, code := statusFor(err)
	body := &output.ErrorBody{Code: code, Message: err.Error()}
	var oe *output.Error
	if errors.As(err, &oe) {
		body.Hint = oe.Hint
		if len(oe.Details) > 0 {
			body.Details = oe.Details
		}
	}
	var ze *zernio.Error
	if errors.As(err, &ze) {
		if ze.RequestID != "" {
			body.Details = map[string]any{"request_id": ze.RequestID}
		}
		if ze.IsAuth() {
			body.Hint = "Check the API key for this profile."
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(output.Envelope{OK: false, Error: body, Meta: output.Meta{Version: version.Version}})
}

func statusFor(err error) (int, string) {
	var ze *zernio.Error
	if errors.As(err, &ze) {
		switch {
		case ze.IsAuth():
			return http.StatusUnauthorized, "auth"
		case ze.IsNotFound():
			return http.StatusNotFound, "not_found"
		case ze.IsRateLimited():
			return http.StatusTooManyRequests, "rate_limited"
		case ze.IsNetwork():
			return http.StatusBadGateway, "network"
		case ze.Status >= 500:
			return http.StatusBadGateway, "server"
		default:
			return http.StatusBadRequest, "api"
		}
	}
	if errors.Is(err, drafts.ErrNotFound) {
		return http.StatusNotFound, "not_found"
	}
	var oe *output.Error
	if errors.As(err, &oe) {
		switch oe.Code {
		case "usage":
			return http.StatusBadRequest, "usage"
		case "auth":
			return http.StatusUnauthorized, "auth"
		case "not_found":
			return http.StatusNotFound, "not_found"
		case "rate_limited":
			return http.StatusTooManyRequests, "rate_limited"
		case "conflict":
			return http.StatusConflict, "conflict"
		}
	}
	if strings.Contains(err.Error(), "context canceled") {
		return http.StatusRequestTimeout, "timeout"
	}
	return http.StatusInternalServerError, "server"
}
