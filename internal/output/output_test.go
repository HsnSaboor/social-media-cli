package output

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestExitCodes(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{nil, 0},
		{New("usage", "bad"), 2},
		{New("auth", "bad"), 3},
		{New("not_found", "bad"), 4},
		{New("rate_limited", "bad"), 5},
		{New("network", "bad"), 6},
		{New("server", "bad"), 7},
		{New("conflict", "bad"), 8},
		{New("weird", "bad"), 1},
		{errors.New("plain"), 1},
	}
	for _, c := range cases {
		if got := ExitCode(c.err); got != c.want {
			t.Errorf("ExitCode(%v) = %d, want %d", c.err, got, c.want)
		}
	}
}

func TestEmitJSONEnvelope(t *testing.T) {
	var out, errOut bytes.Buffer
	w := NewWriter(&out, &errOut)
	w.JSON = true
	w.Version = "1.2.3"
	w.Profile = "work"
	if code := w.Emit(map[string]string{"id": "x"}, nil); code != 0 {
		t.Fatalf("code = %d", code)
	}
	var env Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("invalid JSON: %v: %s", err, out.String())
	}
	if !env.OK || env.Meta.Profile != "work" || env.Meta.Version != "1.2.3" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	if env.Error != nil {
		t.Fatalf("error = %+v, want nil", env.Error)
	}
}

func TestEmitErrorEnvelope(t *testing.T) {
	var out, errOut bytes.Buffer
	w := NewWriter(&out, &errOut)
	w.JSON = true
	err := New("auth", "nope").Hintf("check the key")
	if code := w.Emit(nil, err); code != 3 {
		t.Fatalf("code = %d, want 3", code)
	}
	var env Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.OK || env.Data != nil || env.Error == nil || env.Error.Code != "auth" || env.Error.Hint != "check the key" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
}

func TestEmitHumanTable(t *testing.T) {
	var out, errOut bytes.Buffer
	w := NewWriter(&out, &errOut)
	data := Table{Headers: []string{"ID", "STATUS"}, Rows: [][]string{{"a", "ok"}, {"bb", "bad"}}}
	if code := w.Emit(data, nil); code != 0 {
		t.Fatalf("code = %d", code)
	}
	got := out.String()
	if !strings.Contains(got, "ID") || !strings.Contains(got, "STATUS") || !strings.Contains(got, "bb") {
		t.Fatalf("table missing content: %q", got)
	}
	if strings.Contains(got, "{") {
		t.Fatalf("table mode leaked JSON: %q", got)
	}
}

func TestEmitHumanText(t *testing.T) {
	var out, errOut bytes.Buffer
	w := NewWriter(&out, &errOut)
	if code := w.Emit(Text("# hello\n"), nil); code != 0 {
		t.Fatalf("code = %d", code)
	}
	if out.String() != "# hello\n" {
		t.Fatalf("out = %q", out.String())
	}
}

func TestEmitHumanErrorWritesStderr(t *testing.T) {
	var out, errOut bytes.Buffer
	w := NewWriter(&out, &errOut)
	if code := w.Emit(nil, New("network", "boom")); code != 6 {
		t.Fatalf("code = %d, want 6", code)
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", out.String())
	}
	if !strings.Contains(errOut.String(), "boom") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}
