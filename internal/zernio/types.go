package zernio

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

// Pagination is the v2 cursor block returned by list endpoints.
type Pagination struct {
	NextCursor string `json:"nextCursor"`
	HasMore    bool   `json:"hasMore"`
}

// NextCursor extracts pagination.nextCursor and pagination.hasMore.
func NextCursor(raw json.RawMessage) (cursor string, more bool) {
	var env struct {
		Pagination Pagination `json:"pagination"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", false
	}
	return env.Pagination.NextCursor, env.Pagination.HasMore
}

// Paginate walks every page of a list endpoint, calling fn with each raw page.
// The query is copied, never mutated for the caller.
func (c *Client) Paginate(ctx context.Context, path string, query url.Values, fn func(json.RawMessage) error) error {
	q := url.Values{}
	for k, vs := range query {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	for {
		resp, err := c.Do(ctx, http.MethodGet, path, q, nil, nil)
		if err != nil {
			return err
		}
		if err := fn(resp.Body); err != nil {
			return err
		}
		cursor, more := NextCursor(resp.Body)
		if !more || cursor == "" {
			return nil
		}
		q.Set("cursor", cursor)
	}
}

// Profile is a Zernio profile (a container of connected accounts).
type Profile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color,omitempty"`
	Timezone  string `json:"timezone,omitempty"`
	External  string `json:"externalId,omitempty"`
	IsDefault bool   `json:"isDefault,omitempty"`
}

// Account is one connected channel.
type Account struct {
	ID                string `json:"id"`
	Platform          string `json:"platform"`
	Username          string `json:"username,omitempty"`
	ProfileID         string `json:"profileId,omitempty"`
	Status            string `json:"status,omitempty"`
	NeedsReconnection bool   `json:"needsReconnection,omitempty"`
	IsEnabled         bool   `json:"isEnabled,omitempty"`
}

// PostPlatform is one destination of a post.
type PostPlatform struct {
	Platform        string `json:"platform"`
	AccountID       string `json:"accountId"`
	Status          string `json:"status,omitempty"`
	ScheduledFor    string `json:"scheduledFor,omitempty"`
	PlatformPostURL string `json:"platformPostUrl,omitempty"`
	ErrorMessage    string `json:"errorMessage,omitempty"`
	ErrorCategory   string `json:"errorCategory,omitempty"`
	ErrorSource     string `json:"errorSource,omitempty"`
}

// Post is the subset of a Zernio post the CLI reads.
type Post struct {
	ID           string         `json:"id"`
	Status       string         `json:"status"`
	Title        string         `json:"title,omitempty"`
	ProfileID    string         `json:"profileId,omitempty"`
	ScheduledFor string         `json:"scheduledFor,omitempty"`
	Timezone     string         `json:"timezone,omitempty"`
	Visibility   string         `json:"visibility,omitempty"`
	Platforms    []PostPlatform `json:"platforms,omitempty"`
	MediaItems   []any          `json:"mediaItems,omitempty"`
}

// Workspace is the identity a key acts as.
type Workspace struct {
	ID   string `json:"workspaceId"`
	Name string `json:"workspaceName"`
}

// Webhook is a Zernio webhook endpoint.
type Webhook struct {
	ID       string   `json:"id"`
	URL      string   `json:"url"`
	Events   []string `json:"events,omitempty"`
	Profiles []string `json:"profileIds,omitempty"`
	Accounts []string `json:"accountIds,omitempty"`
}
