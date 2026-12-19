package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/output"
)

type accountMetric struct {
	AccountID string              `json:"accountId"`
	Platform  string              `json:"platform"`
	ProfileID string              `json:"profileId"`
	Username  string              `json:"username"`
	Metrics   map[string]*float64 `json:"metrics"`
}

type accountPage struct {
	Data []accountMetric `json:"data"`
}

var platformOrder = []string{"youtube", "instagram", "facebook", "tiktok", "threads", "pinterest"}

func platformRank(platform string) int {
	for i, p := range platformOrder {
		if p == platform {
			return i
		}
	}
	return len(platformOrder)
}

// newAnalyticsCmd reads account metrics from every workspace of a group and
// prints one combined table, so several Zernio workspaces feel like one account.
type accountRef struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
	Username string `json:"username"`
}

type postMetric struct {
	AccountID       string              `json:"accountId"`
	Platform        string              `json:"platform"`
	PlatformPostURL string              `json:"platformPostUrl"`
	PublishedAt     string              `json:"publishedAt"`
	Metrics         map[string]*float64 `json:"metrics"`
}

type postPage struct {
	Data []postMetric `json:"data"`
}

// postMetrics reads per-post metrics for every account of the given profiles.
func postMetrics(a *App, profiles []string, from, to, platform string) ([]postMetric, error) {
	var rows []postMetric
	for _, profile := range profiles {
		saved := a.Profile
		a.Profile = profile
		resp, err := a.call(context.Background(), http.MethodGet, "/accounts", nil, nil)
		if err != nil {
			a.Profile = saved
			return nil, err
		}
		var accounts struct {
			Data []accountRef `json:"data"`
		}
		if err := json.Unmarshal(resp.Body, &accounts); err != nil {
			a.Profile = saved
			return nil, err
		}
		for _, account := range accounts.Data {
			if platform != "" && account.Platform != platform {
				continue
			}
			q := url.Values{}
			q.Set("accountId", account.ID)
			q.Set("fromDate", from)
			q.Set("toDate", to)
			q.Set("sort", "published-desc")
			resp, err := a.call(context.Background(), http.MethodGet, "/metrics/posts", q, nil)
			if err != nil {
				a.Profile = saved
				return nil, err
			}
			var page postPage
			if err := json.Unmarshal(resp.Body, &page); err != nil {
				a.Profile = saved
				return nil, err
			}
			for _, item := range page.Data {
				item.AccountID = account.Username
				item.Platform = account.Platform
				rows = append(rows, item)
			}
		}
		a.Profile = saved
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].PublishedAt > rows[j].PublishedAt })
	return rows, nil
}

func newAnalyticsCmd(a *App) *cobra.Command {
	var from, to, platform, by string
	cmd := &cobra.Command{
		Use:   "analytics <group|profile>",
		Short: "Combined account analytics across a group's workspaces",
		Long: `Read followers, views, reach, engagement and post counts per platform.

The target is a group (see "smc group") or a single workspace profile.
Defaults to the last 30 days.

  smc analytics mualim
  smc analytics mualim --from=2026-12-01 --to=2026-12-19 --platform=youtube`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := args[0]
			profiles := []string{target}
			group := ""
			if g, ok := a.Config.Groups[target]; ok && len(g) > 0 {
				profiles = g
				group = target
			} else if _, ok := a.Config.Profiles[target]; !ok {
				return a.emit(nil, output.New("not_found", target+" is neither a group nor a profile"))
			}
			if to == "" {
				to = time.Now().UTC().Format("2006-01-02")
			}
			if from == "" {
				from = time.Now().UTC().AddDate(0, 0, -30).Format("2006-01-02")
			}

			if by == "post" {
				posts, err := postMetrics(a, profiles, from, to, platform)
				if err != nil {
					return a.emit(nil, err)
				}
				t := output.Table{Headers: []string{"PUBLISHED", "PLATFORM", "ACCOUNT", "VIEWS", "LIKES", "COMMENTS", "SHARES", "URL"}}
				var views, likes, comments, shares float64
				for _, p := range posts {
					v, vok := metricValue(p, "views")
					l, lok := metricValue(p, "likes")
					c, cok := metricValue(p, "comments")
					sh, shok := metricValue(p, "shares")
					views += v
					likes += l
					comments += c
					shares += sh
					t.Rows = append(t.Rows, []string{
						p.PublishedAt, p.Platform, p.AccountID,
						metricText(v, vok), metricText(l, lok), metricText(c, cok), metricText(sh, shok),
						p.PlatformPostURL,
					})
				}
				t.Rows = append(t.Rows, []string{"TOTAL", "", "", metricText(views, true), metricText(likes, true), metricText(comments, true), metricText(shares, true), ""})
				return a.emit(t, nil)
			}

			var rows []accountMetric
			for _, profile := range profiles {
				q := url.Values{}
				q.Set("fromDate", from)
				q.Set("toDate", to)
				q.Set("granularity", "total")
				saved := a.Profile
				a.Profile = profile
				resp, err := a.call(context.Background(), http.MethodGet, "/metrics/accounts", q, nil)
				a.Profile = saved
				if err != nil {
					return a.emit(nil, err)
				}
				var page accountPage
				if err := json.Unmarshal(resp.Body, &page); err != nil {
					return a.emit(nil, err)
				}
				for _, row := range page.Data {
					row.ProfileID = profile
					if platform != "" && row.Platform != platform {
						continue
					}
					rows = append(rows, row)
				}
			}
			sort.SliceStable(rows, func(i, j int) bool {
				ri, rj := platformRank(rows[i].Platform), platformRank(rows[j].Platform)
				if ri != rj {
					return ri < rj
				}
				if rows[i].ProfileID != rows[j].ProfileID {
					return rows[i].ProfileID < rows[j].ProfileID
				}
				return rows[i].Username < rows[j].Username
			})

			metrics := []string{"followers", "postCount", "views", "reach", "likes", "comments", "shares", "engagement"}
			t := output.Table{Headers: []string{"PLATFORM", "ACCOUNT", "WORKSPACE"}}
			for _, m := range metrics {
				t.Headers = append(t.Headers, strings.ToUpper(m))
			}
			totals := make([]float64, len(metrics))
			for _, row := range rows {
				line := []string{row.Platform, row.Username, row.ProfileID}
				for i, m := range metrics {
					v := metric(row, m)
					totals[i] += v
					line = append(line, number(v))
				}
				t.Rows = append(t.Rows, line)
			}
			total := []string{"TOTAL", fmt.Sprintf("%s..%s", from, to), group}
			if group == "" {
				total[2] = profiles[0]
			}
			for _, v := range totals {
				total = append(total, number(v))
			}
			t.Rows = append(t.Rows, total)
			return a.emit(t, nil)
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "first day (YYYY-MM-DD)")
	cmd.Flags().StringVar(&to, "to", "", "last day (YYYY-MM-DD)")
	cmd.Flags().StringVar(&platform, "platform", "", "only one platform")
	cmd.Flags().StringVar(&by, "by", "account", "account or post")
	return cmd
}

func metric(row accountMetric, name string) float64 {
	if v, ok := row.Metrics[name]; ok && v != nil {
		return *v
	}
	return 0
}

func metricValue(row postMetric, name string) (float64, bool) {
	if v, ok := row.Metrics[name]; ok && v != nil {
		return *v, true
	}
	return 0, false
}

// metricText keeps a real zero distinct from "the platform reported nothing".
func metricText(v float64, ok bool) string {
	if !ok {
		return "-"
	}
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.1f", v)
}

func number(v float64) string {
	if v == 0 {
		return "-"
	}
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%.1f", v)
}
