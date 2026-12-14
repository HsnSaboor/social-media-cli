// Package drafts stores local content drafts as files on disk with a SQLite
// index. Files are the source of truth an agent edits; the database makes them
// queryable and is safe to rebuild from disk.
package drafts

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

// Statuses a draft can hold locally.
const (
	StatusDraft     = "draft"
	StatusApproved  = "approved"
	StatusScheduled = "scheduled"
	StatusPublished = "published"
	StatusFailed    = "failed"
)

// ErrNotFound is returned for an unknown draft id.
var ErrNotFound = errors.New("draft not found")

// Draft is one piece of content being prepared.
type Draft struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	Media        []string  `json:"media"`
	Platforms    []string  `json:"platforms"`
	Status       string    `json:"status"`
	ZernioPostID string    `json:"zernio_post_id,omitempty"`
	ScheduledFor string    `json:"scheduled_for,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Store is the drafts index plus its content directory.
type Store struct {
	dir string
	db  *sql.DB
}

// Open opens (creating if needed) the draft directory and index.
func Open(dir, dbPath string) (*Store, error) {
	if dir == "" {
		dir = "drafts"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if parent := filepath.Dir(dbPath); parent != "" && parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("drafts schema: %w", err)
	}
	return &Store{dir: dir, db: db}, nil
}

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

// Dir is the drafts root.
func (s *Store) Dir() string { return s.dir }

// Path is the directory holding one draft's files.
func (s *Store) Path(id string) string { return filepath.Join(s.dir, id) }

// Create writes a draft's files and index row.
func (s *Store) Create(ctx context.Context, d Draft) (Draft, error) {
	if d.ID == "" {
		d.ID = NewID()
	}
	if d.Status == "" {
		d.Status = StatusDraft
	}
	now := time.Now().UTC()
	d.CreatedAt = now
	d.UpdatedAt = now
	if d.Media == nil {
		d.Media = []string{}
	}
	if d.Platforms == nil {
		d.Platforms = []string{}
	}
	if err := s.writeFiles(d); err != nil {
		return Draft{}, err
	}
	media, _ := json.Marshal(d.Media)
	platforms, _ := json.Marshal(d.Platforms)
	_, err := s.db.ExecContext(ctx, `INSERT INTO drafts
		(id,title,body,media,platforms,status,zernio_post_id,scheduled_for,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		d.ID, d.Title, d.Body, string(media), string(platforms), d.Status, d.ZernioPostID, d.ScheduledFor,
		now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err != nil {
		return Draft{}, err
	}
	return d, nil
}

// Update rewrites the files and row of an existing draft.
func (s *Store) Update(ctx context.Context, d Draft) (Draft, error) {
	existing, err := s.Get(ctx, d.ID)
	if err != nil {
		return Draft{}, err
	}
	d.CreatedAt = existing.CreatedAt
	d.UpdatedAt = time.Now().UTC()
	if d.Media == nil {
		d.Media = existing.Media
	}
	if d.Platforms == nil {
		d.Platforms = existing.Platforms
	}
	if d.Status == "" {
		d.Status = existing.Status
	}
	if err := s.writeFiles(d); err != nil {
		return Draft{}, err
	}
	media, _ := json.Marshal(d.Media)
	platforms, _ := json.Marshal(d.Platforms)
	_, err = s.db.ExecContext(ctx, `UPDATE drafts SET
		title=?, body=?, media=?, platforms=?, status=?, zernio_post_id=?, scheduled_for=?, updated_at=?
		WHERE id=?`,
		d.Title, d.Body, string(media), string(platforms), d.Status, d.ZernioPostID, d.ScheduledFor,
		d.UpdatedAt.Format(time.RFC3339), d.ID)
	if err != nil {
		return Draft{}, err
	}
	return d, nil
}

// Get reads one draft, preferring the file content on disk.
func (s *Store) Get(ctx context.Context, id string) (Draft, error) {
	row := s.db.QueryRowContext(ctx, `SELECT id,title,body,media,platforms,status,zernio_post_id,scheduled_for,created_at,updated_at FROM drafts WHERE id=?`, id)
	d, err := scanDraft(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Draft{}, ErrNotFound
	}
	if err != nil {
		return Draft{}, err
	}
	if body, err := os.ReadFile(filepath.Join(s.Path(d.ID), "post.md")); err == nil {
		d.Body = string(body)
	}
	return d, nil
}

// List returns drafts filtered by status (empty means all), newest first.
func (s *Store) List(ctx context.Context, status string) ([]Draft, error) {
	query := `SELECT id,title,body,media,platforms,status,zernio_post_id,scheduled_for,created_at,updated_at FROM drafts`
	args := []any{}
	if status != "" {
		query += ` WHERE status=?`
		args = append(args, status)
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Draft
	for rows.Next() {
		d, err := scanDraft(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Delete removes the row and its files.
func (s *Store) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM drafts WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return os.RemoveAll(s.Path(id))
}

// AddMedia copies a file into the draft and records it.
func (s *Store) AddMedia(ctx context.Context, id, src string) (Draft, error) {
	d, err := s.Get(ctx, id)
	if err != nil {
		return Draft{}, err
	}
	mediaDir := filepath.Join(s.Path(id), "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return Draft{}, err
	}
	dst := filepath.Join(mediaDir, filepath.Base(src))
	if err := copyFile(src, dst); err != nil {
		return Draft{}, err
	}
	d.Media = append(d.Media, filepath.ToSlash(filepath.Join("media", filepath.Base(src))))
	return s.Update(ctx, d)
}

func (s *Store) writeFiles(d Draft) error {
	dir := s.Path(d.ID)
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "post.md"), []byte(d.Body), 0o644)
}

func scanDraft(sc interface{ Scan(...any) error }) (Draft, error) {
	var (
		d                    Draft
		media, platforms     string
		createdAt, updatedAt string
	)
	if err := sc.Scan(&d.ID, &d.Title, &d.Body, &media, &platforms, &d.Status, &d.ZernioPostID, &d.ScheduledFor, &createdAt, &updatedAt); err != nil {
		return Draft{}, err
	}
	_ = json.Unmarshal([]byte(media), &d.Media)
	_ = json.Unmarshal([]byte(platforms), &d.Platforms)
	d.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	d.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return d, nil
}

// NewID returns a sortable, unique draft id.
func NewID() string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	return "d_" + time.Now().UTC().Format("20060102T150405") + "_" + hex.EncodeToString(b[:])
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
