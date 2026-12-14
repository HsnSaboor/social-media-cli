// Package output defines the output contract shared by every command: exactly
// one JSON envelope per invocation on stdout, or a human table on a terminal.
//
// Agents consume the envelope; humans get the table. Both carry the same data,
// so nothing is only available in one mode.
package output

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"text/tabwriter"
	"time"
)

// Meta describes the invocation that produced an envelope.
type Meta struct {
	Version    string `json:"version"`
	Profile    string `json:"profile,omitempty"`
	RequestID  string `json:"request_id,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// Envelope is the single object printed for every command, success or failure.
type Envelope struct {
	OK    bool       `json:"ok"`
	Data  any        `json:"data"`
	Meta  Meta       `json:"meta"`
	Error *ErrorBody `json:"error"`
}

// ErrorBody is the machine-readable description of a failed invocation.
type ErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Hint    string         `json:"hint,omitempty"`
	Details map[string]any `json:"details,omitempty"`
}

// Error is the CLI's own error type. Its Code decides the process exit code.
type Error struct {
	Code    string
	Message string
	Hint    string
	Details map[string]any
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil && e.Message == "" {
		return e.Err.Error()
	}
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

// Unwrap exposes the underlying error for errors.Is/As.
func (e *Error) Unwrap() error { return e.Err }

// New builds an Error with a code and message.
func New(code, message string) *Error { return &Error{Code: code, Message: message} }

// Wrap attaches a code and message to an underlying error.
func Wrap(err error, code, message string) *Error {
	return &Error{Code: code, Message: message, Err: err}
}

// Hint returns the error with a hint attached for the human reading it.
func (e *Error) Hintf(format string, args ...any) *Error {
	e.Hint = fmt.Sprintf(format, args...)
	return e
}

// Detail adds one machine-readable detail field.
func (e *Error) Detail(key string, value any) *Error {
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	e.Details[key] = value
	return e
}

// ExitCode maps an error to the documented process exit code.
//
//	0 ok · 1 generic · 2 usage · 3 auth · 4 not found · 5 rate limited
//	6 network/timeout · 7 server · 8 local state/conflict
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var e *Error
	if errors.As(err, &e) {
		switch e.Code {
		case "usage":
			return 2
		case "auth":
			return 3
		case "not_found":
			return 4
		case "rate_limited":
			return 5
		case "network":
			return 6
		case "server":
			return 7
		case "conflict":
			return 8
		}
	}
	return 1
}

// Tabular is data that can render as a human table.
type Tabular interface {
	Table() (headers []string, rows [][]string)
}

// Table is a ready-made Tabular value.
type Table struct {
	Headers []string
	Rows    [][]string
}

// Table implements Tabular.
func (t Table) Table() ([]string, [][]string) { return t.Headers, t.Rows }

// Text prints verbatim in human mode and as a JSON string in JSON mode.
type Text string

// Writer renders command results. Out is the data stream, Err is for human
// diagnostics only, never for data.
type Writer struct {
	Out     io.Writer
	Err     io.Writer
	JSON    bool
	Quiet   bool
	Version string
	Profile string
	Start   time.Time
}

// NewWriter returns a Writer with sensible defaults for the given streams.
func NewWriter(out, errOut io.Writer) *Writer {
	return &Writer{Out: out, Err: errOut, Start: time.Now()}
}

// IsTerminal reports whether w is an interactive terminal.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// Emit prints the result of one command and returns the process exit code.
func (w *Writer) Emit(data any, err error) int {
	code := ExitCode(err)
	meta := Meta{Version: w.Version, Profile: w.Profile}
	if !w.Start.IsZero() {
		meta.DurationMS = time.Since(w.Start).Milliseconds()
	}
	env := Envelope{OK: err == nil, Meta: meta}
	if err != nil {
		env.Error = errorBody(err)
		if id, ok := requestID(err); ok {
			env.Meta.RequestID = id
		}
	} else {
		env.Data = data
	}

	if w.JSON {
		enc := json.NewEncoder(w.Out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(env)
		return code
	}

	if err != nil {
		if !w.Quiet {
			fmt.Fprintf(w.Err, "error: %s\n", env.Error.Message)
			if env.Error.Hint != "" {
				fmt.Fprintf(w.Err, "hint: %s\n", env.Error.Hint)
			}
			if env.Meta.RequestID != "" {
				fmt.Fprintf(w.Err, "request: %s\n", env.Meta.RequestID)
			}
		}
		return code
	}

	switch v := data.(type) {
	case nil:
	case Tabular:
		writeTable(w.Out, v)
	case Text:
		fmt.Fprint(w.Out, string(v))
	default:
		pretty(w.Out, v)
	}
	return code
}

// Fail prints only an error, for commands that produce no data.
func (w *Writer) Fail(err error) int { return w.Emit(nil, err) }

func errorBody(err error) *ErrorBody {
	var e *Error
	if errors.As(err, &e) {
		body := &ErrorBody{Code: e.Code, Message: e.Message, Hint: e.Hint}
		if body.Message == "" {
			body.Message = e.Error()
		}
		if len(e.Details) > 0 {
			body.Details = e.Details
		}
		return body
	}
	return &ErrorBody{Code: "error", Message: err.Error()}
}

func requestID(err error) (string, bool) {
	var e *Error
	if !errors.As(err, &e) || e.Details == nil {
		return "", false
	}
	id, ok := e.Details["request_id"].(string)
	return id, ok && id != ""
}

func writeTable(w io.Writer, t Tabular) {
	headers, rows := t.Table()
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	for i, h := range headers {
		if i > 0 {
			fmt.Fprint(tw, "\t")
		}
		fmt.Fprint(tw, h)
	}
	fmt.Fprintln(tw)
	for _, row := range rows {
		for i, cell := range row {
			if i > 0 {
				fmt.Fprint(tw, "\t")
			}
			fmt.Fprint(tw, cell)
		}
		fmt.Fprintln(tw)
	}
	_ = tw.Flush()
}

func pretty(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
