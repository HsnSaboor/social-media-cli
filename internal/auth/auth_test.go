package auth

import (
	"errors"
	"net/http/httptest"
	"testing"
)

func TestCheck(t *testing.T) {
	g := NewGuard("correct horse", 100, 100)
	if err := g.Check("correct horse"); err != nil {
		t.Fatalf("valid password rejected: %v", err)
	}
	if err := g.Check("wrong"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestLockout(t *testing.T) {
	g := NewGuard("pw", 1000, 1000)
	for i := 0; i < g.maxFailures; i++ {
		if err := g.Check("bad"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if err := g.Check("pw"); !errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v, want ErrLocked even for the right password", err)
	}
}

func TestRateLimit(t *testing.T) {
	g := NewGuard("pw", 0.0001, 2)
	_ = g.Check("bad")
	_ = g.Check("bad")
	if err := g.Check("bad"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
}

func TestBearer(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Authorization", "Bearer abc123")
	if got := Bearer(r); got != "abc123" {
		t.Fatalf("Bearer = %q", got)
	}
	r.Header.Set("Authorization", "Basic abc")
	if got := Bearer(r); got != "" {
		t.Fatalf("Bearer(Basic) = %q, want empty", got)
	}
}
