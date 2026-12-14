package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/config"
	"github.com/HsnSaboor/social-media-cli/internal/output"
)

func newEventsCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "events", Short: "Pull webhook events spooled by the Content Worker"}

	var after, limit int
	var ack bool
	pull := &cobra.Command{
		Use:   "pull",
		Short: "Fetch pending events from content.mualim.app",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			password, err := config.ServerPassword(a.Config.Server.PasswordEnv)
			if err != nil {
				return a.emit(nil, err)
			}
			endpoint := strings.TrimRight(a.Config.WorkerURL, "/") + "/pull?" + url.Values{
				"after": {fmt.Sprint(after)},
				"limit": {fmt.Sprint(limit)},
			}.Encode()
			raw, err := workerRequest(cmd.Context(), http.MethodGet, endpoint, password, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			if ack {
				var page struct {
					Data struct {
						Events []struct {
							ID string `json:"id"`
						} `json:"events"`
					} `json:"data"`
				}
				if err := json.Unmarshal(raw, &page); err == nil && len(page.Data.Events) > 0 {
					ids := make([]string, 0, len(page.Data.Events))
					for _, e := range page.Data.Events {
						ids = append(ids, e.ID)
					}
					if _, err := workerRequest(cmd.Context(), http.MethodPost, strings.TrimRight(a.Config.WorkerURL, "/")+"/ack", password, map[string]any{"ids": ids}); err != nil {
						return a.emit(nil, err)
					}
				}
			}
			return a.emit(raw, nil)
		},
	}
	pull.Flags().IntVar(&after, "after", 0, "resume after this sequence number")
	pull.Flags().IntVar(&limit, "limit", 50, "page size (1-100)")
	pull.Flags().BoolVar(&ack, "ack", false, "acknowledge the fetched events")

	ackCmd := &cobra.Command{
		Use:   "ack <id...>",
		Short: "Acknowledge events so they are not pulled again",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			password, err := config.ServerPassword(a.Config.Server.PasswordEnv)
			if err != nil {
				return a.emit(nil, err)
			}
			raw, err := workerRequest(cmd.Context(), http.MethodPost, strings.TrimRight(a.Config.WorkerURL, "/")+"/ack", password, map[string]any{"ids": args})
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(raw, nil)
		},
	}

	stats := &cobra.Command{
		Use:   "stats",
		Short: "Pending and delivered counts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			password, err := config.ServerPassword(a.Config.Server.PasswordEnv)
			if err != nil {
				return a.emit(nil, err)
			}
			raw, err := workerRequest(cmd.Context(), http.MethodGet, strings.TrimRight(a.Config.WorkerURL, "/")+"/stats", password, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(raw, nil)
		},
	}

	cmd.AddCommand(pull, ackCmd, stats)
	return cmd
}

func workerRequest(ctx context.Context, method, endpoint, password string, body any) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, output.Wrap(err, "usage", "invalid worker URL")
	}
	req.Header.Set("Authorization", "Bearer "+password)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, output.Wrap(err, "network", "cannot reach "+endpoint)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, output.Wrap(err, "network", "reading response")
	}
	if res.StatusCode >= 400 {
		return nil, output.New("server", fmt.Sprintf("%s: %s", res.Status, strings.TrimSpace(string(data))))
	}
	return data, nil
}
