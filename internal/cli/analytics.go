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
func newAnalyticsCmd(a *App) *cobra.Command {
	var from, to, platform string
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
	return cmd
}

func metric(row accountMetric, name string) float64 {
	if v, ok := row.Metrics[name]; ok && v != nil {
		return *v
	}
	return 0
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
