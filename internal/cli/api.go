package cli

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// newAPICmd is the escape hatch: every Zernio endpoint is reachable even when
// the CLI has no ergonomic command for it.
func newAPICmd(a *App) *cobra.Command {
	var (
		data   string
		dataIn bool
		query  []string
	)
	cmd := &cobra.Command{
		Use:   "api <method> <path>",
		Short: "Call any Zernio endpoint directly",
		Long: `Call any Zernio endpoint directly.

  smc api GET /posts --query limit=5
  smc api POST /posts --data @post.json
  echo '{"text":"hi"}' | smc api POST /messages --data-stdin`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := a.client()
			if err != nil {
				return a.emit(nil, err)
			}
			method := strings.ToUpper(args[0])
			path := args[1]

			var body any
			switch {
			case dataIn:
				raw, err := io.ReadAll(os.Stdin)
				if err != nil {
					return a.emit(nil, err)
				}
				body = raw
			case strings.HasPrefix(data, "@"):
				raw, err := os.ReadFile(strings.TrimPrefix(data, "@"))
				if err != nil {
					return a.emit(nil, err)
				}
				body = raw
			case data != "":
				body = []byte(data)
			}

			q := url.Values{}
			for _, pair := range query {
				k, v, ok := strings.Cut(pair, "=")
				if !ok {
					return a.emit(nil, errUsage("--query expects key=value"))
				}
				q.Add(k, v)
			}

			resp, err := client.Do(cmd.Context(), method, path, q, body, nil)
			if err != nil {
				return a.emit(nil, apiError(err))
			}
			return a.emit(resp.Body, nil)
		},
	}
	cmd.Flags().StringVar(&data, "data", "", "request body: JSON, or @file")
	cmd.Flags().BoolVar(&dataIn, "data-stdin", false, "read the request body from stdin")
	cmd.Flags().StringArrayVar(&query, "query", nil, "query parameter key=value (repeatable)")
	return cmd
}

func errUsage(msg string) error {
	return &usageError{msg}
}

type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

var _ = http.MethodGet
