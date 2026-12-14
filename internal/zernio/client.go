// Package zernio is a thin, complete client for the Zernio API v2.
//
// It deliberately keeps raw response bodies instead of decoding into typed
// models: the CLI must be able to print exactly what the API said, and typed
// models silently drop fields the server adds later. A small typed layer
// (types.go) reads only the fields the CLI itself needs.
package zernio

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is Zernio API v2.
	DefaultBaseURL = "https://api.zernio.com/v2"
	// UserAgent identifies this client.
	UserAgent = "social-media-cli/0.1 (+https://github.com/HsnSaboor/social-media-cli)"
	// maxBodyBytes caps buffered responses.
	maxBodyBytes = 32 << 20
)

// Client talks to one Zernio workspace.
type Client struct {
	BaseURL    string
	APIKey     string
	HTTP       *http.Client
	MaxRetries int           // zero means 3, negative disables retries
	Backoff    time.Duration // base delay, zero means 500ms
}

// Response is a successful (2xx) API answer.
type Response struct {
	Status int
	Header http.Header
	Body   json.RawMessage
}

// Error is a non-2xx answer or a transport failure.
type Error struct {
	Status    int
	Code      string
	Type      string
	Message   string
	Param     string
	RequestID string
	DocURL    string
	Retryable bool
	Details   any
	Raw       json.RawMessage
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return e.Message
	}
	if e.Code != "" {
		return fmt.Sprintf("%s (%d %s)", e.Message, e.Status, e.Code)
	}
	return fmt.Sprintf("%s (%d)", e.Message, e.Status)
}

// IsRateLimited reports whether the API refused the call for rate limits.
func (e *Error) IsRateLimited() bool {
	return e.Status == http.StatusTooManyRequests || e.Code == "rate_limited"
}

// IsAuth reports whether the key or its permissions were rejected.
func (e *Error) IsAuth() bool {
	return e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
}

// IsNotFound reports a missing resource.
func (e *Error) IsNotFound() bool { return e.Status == http.StatusNotFound }

// IsNetwork reports a transport-level failure (no HTTP status).
func (e *Error) IsNetwork() bool { return e.Status == 0 }

// RetryAfter is the server-requested wait, if any.
func (e *Error) RetryAfter() time.Duration {
	if e.Details == nil {
		return 0
	}
	m, ok := e.Details.(map[string]any)
	if !ok {
		return 0
	}
	v, ok := m["retry_after_seconds"].(float64)
	if !ok || v <= 0 {
		return 0
	}
	return time.Duration(v) * time.Second
}

// Do performs one API call, retrying 429, 5xx and transport errors with
// exponential backoff and jitter, honouring Retry-After.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body any, header http.Header) (*Response, error) {
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 60 * time.Second}
	}
	endpoint, err := c.endpoint(path, query)
	if err != nil {
		return nil, err
	}
	payload, err := encodeBody(body)
	if err != nil {
		return nil, err
	}

	retries := c.MaxRetries
	if retries == 0 {
		retries = 3
	} else if retries < 0 {
		retries = 0
	}
	base := c.Backoff
	if base <= 0 {
		base = 500 * time.Millisecond
	}

	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			delay := backoffDelay(base, attempt, lastErr)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
		resp, retryable, err := c.attempt(ctx, method, endpoint, payload, header)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !retryable {
			return nil, err
		}
	}
	return nil, lastErr
}

func (c *Client) attempt(ctx context.Context, method, endpoint string, payload []byte, header http.Header) (*Response, bool, error) {
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, false, &Error{Code: "invalid_request", Message: err.Error()}
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	if req.Header.Get("Idempotency-Key") == "" && needsIdempotency(method) {
		req.Header.Set("Idempotency-Key", NewIdempotencyKey())
	}

	res, err := c.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		return nil, true, &Error{Code: "network_error", Message: err.Error(), Retryable: true}
	}
	defer res.Body.Close()

	data, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes))
	if err != nil {
		return nil, true, &Error{Code: "network_error", Message: err.Error(), Retryable: true}
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return &Response{Status: res.StatusCode, Header: res.Header, Body: json.RawMessage(data)}, false, nil
	}
	apiErr := parseError(res.StatusCode, res.Header, data)
	return nil, apiErr.Retryable || res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500, apiErr
}

func (c *Client) endpoint(path string, query url.Values) (string, error) {
	raw := path
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		base := c.BaseURL
		if base == "" {
			base = DefaultBaseURL
		}
		raw = strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
	}
	if len(query) == 0 {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	q := u.Query()
	for k, vs := range query {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func encodeBody(body any) ([]byte, error) {
	switch b := body.(type) {
	case nil:
		return nil, nil
	case json.RawMessage:
		return b, nil
	case []byte:
		return b, nil
	case string:
		return []byte(b), nil
	default:
		return json.Marshal(b)
	}
}

func needsIdempotency(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
		return true
	}
	return false
}

// NewIdempotencyKey returns a random UUIDv4.
func NewIdempotencyKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s", hex.EncodeToString(b[0:4]), hex.EncodeToString(b[4:6]), hex.EncodeToString(b[6:8]), hex.EncodeToString(b[8:10]), hex.EncodeToString(b[10:16]))
}

func backoffDelay(base time.Duration, attempt int, lastErr error) time.Duration {
	if e, ok := lastErr.(*Error); ok {
		if d := retryAfterFromHeader(e); d > 0 {
			return d
		}
	}
	d := float64(base) * math.Pow(2, float64(attempt-1))
	if d > float64(30*time.Second) {
		d = float64(30 * time.Second)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(d/4)+1))
	if err != nil {
		return time.Duration(d)
	}
	return time.Duration(d) + time.Duration(n.Int64())
}

func retryAfterFromHeader(e *Error) time.Duration {
	if e.Details == nil {
		return 0
	}
	m, ok := e.Details.(map[string]any)
	if !ok {
		return 0
	}
	v, _ := m["retry_after_seconds"].(float64)
	if v <= 0 {
		return 0
	}
	return time.Duration(v) * time.Second
}

func parseError(status int, header http.Header, body []byte) *Error {
	e := &Error{Status: status, Raw: json.RawMessage(body)}

	var v2 struct {
		Error struct {
			Code      string          `json:"code"`
			Type      string          `json:"type"`
			Message   string          `json:"message"`
			Param     string          `json:"param"`
			RequestID string          `json:"requestId"`
			Retryable bool            `json:"retryable"`
			DocURL    string          `json:"docUrl"`
			Details   json.RawMessage `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &v2); err == nil && (v2.Error.Code != "" || v2.Error.Message != "") {
		e.Code = v2.Error.Code
		e.Type = v2.Error.Type
		e.Message = v2.Error.Message
		e.Param = v2.Error.Param
		e.RequestID = v2.Error.RequestID
		e.Retryable = v2.Error.Retryable
		e.DocURL = v2.Error.DocURL
		if len(v2.Error.Details) > 0 {
			var details any
			if json.Unmarshal(v2.Error.Details, &details) == nil {
				e.Details = details
			}
		}
	} else {
		var v1 struct {
			Error   string          `json:"error"`
			Type    string          `json:"type"`
			Code    string          `json:"code"`
			Param   string          `json:"param"`
			Details json.RawMessage `json:"details"`
		}
		if json.Unmarshal(body, &v1) == nil {
			e.Message = v1.Error
			e.Type = v1.Type
			e.Code = v1.Code
			e.Param = v1.Param
			if len(v1.Details) > 0 {
				var details any
				if json.Unmarshal(v1.Details, &details) == nil {
					e.Details = details
				}
			}
		}
	}
	if e.Message == "" {
		e.Message = http.StatusText(status)
	}
	if e.Code == "" {
		e.Code = strings.ToLower(strings.ReplaceAll(http.StatusText(status), " ", "_"))
	}
	if ra := header.Get("Retry-After"); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil {
			if e.Details == nil {
				e.Details = map[string]any{}
			}
			if m, ok := e.Details.(map[string]any); ok {
				m["retry_after_seconds"] = float64(secs)
			}
		}
	}
	return e
}

// AsError extracts an *Error from err.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
