package drafts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "drafts"), filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dir
}

func TestCreateGetList(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	d, err := s.Create(ctx, Draft{Title: "first", Body: "hello", Platforms: []string{"x:acc1"}})
	if err != nil {
		t.Fatal(err)
	}
	if d.ID == "" || d.Status != StatusDraft {
		t.Fatalf("created = %+v", d)
	}
	got, err := s.Get(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "first" || got.Body != "hello" || len(got.Platforms) != 1 {
		t.Fatalf("got = %+v", got)
	}
	list, err := s.List(ctx, StatusDraft)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if _, err := s.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestFilesAreSourceOfTruth(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	d, err := s.Create(ctx, Draft{Title: "t", Body: "original"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Path(d.ID), "post.md")
	if err := os.WriteFile(path, []byte("edited on disk"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Body != "edited on disk" {
		t.Fatalf("body = %q, want the file content", got.Body)
	}
}

func TestUpdate(t *testing.T) {
	s, _ := openTemp(t)
	ctx := context.Background()
	d, _ := s.Create(ctx, Draft{Title: "t", Body: "b"})
	d.Status = StatusApproved
	d.ScheduledFor = "2026-12-20T10:00:00Z"
	updated, err := s.Update(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != StatusApproved || updated.ScheduledFor == "" {
		t.Fatalf("updated = %+v", updated)
	}
	got, _ := s.Get(ctx, d.ID)
	if got.Status != StatusApproved {
		t.Fatalf("status = %q", got.Status)
	}
}

func TestAddMediaAndDelete(t *testing.T) {
	s, dir := openTemp(t)
	ctx := context.Background()
	d, _ := s.Create(ctx, Draft{Title: "t"})
	src := filepath.Join(dir, "pic.png")
	if err := os.WriteFile(src, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	updated, err := s.AddMedia(ctx, d.ID, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Media) != 1 {
		t.Fatalf("media = %v", updated.Media)
	}
	if _, err := os.Stat(filepath.Join(s.Path(d.ID), updated.Media[0])); err != nil {
		t.Fatalf("media file missing: %v", err)
	}
	if err := s.Delete(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Path(d.ID)); !os.IsNotExist(err) {
		t.Fatalf("draft dir still exists: %v", err)
	}
	if err := s.Delete(ctx, d.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
