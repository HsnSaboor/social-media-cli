package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/drafts"
	"github.com/HsnSaboor/social-media-cli/internal/output"
)

func (a *App) draftsStore() (*drafts.Store, error) {
	return drafts.Open(a.DraftsDir, a.DBPath)
}

func draftTable(list []drafts.Draft) output.Table {
	t := output.Table{Headers: []string{"ID", "STATUS", "PLATFORMS", "UPDATED", "TITLE"}}
	for _, d := range list {
		t.Rows = append(t.Rows, []string{
			d.ID, d.Status, strings.Join(d.Platforms, ","), d.UpdatedAt.Format("2006-01-02 15:04"), d.Title,
		})
	}
	return t
}

func newDraftsCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "drafts", Short: "Local drafts: files an agent edits, indexed in SQLite"}

	var title, body, bodyFile string
	var platforms []string
	create := &cobra.Command{
		Use:   "create",
		Short: "Create a draft (post.md plus a SQLite row)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if bodyFile != "" {
				data, err := os.ReadFile(bodyFile)
				if err != nil {
					return a.emit(nil, err)
				}
				body = string(data)
			}
			store, err := a.draftsStore()
			if err != nil {
				return a.emit(nil, err)
			}
			defer store.Close()
			d, err := store.Create(cmd.Context(), drafts.Draft{Title: title, Body: body, Platforms: platforms})
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(d, nil)
		},
	}
	create.Flags().StringVar(&title, "title", "", "draft title")
	create.Flags().StringVar(&body, "body", "", "draft body (markdown)")
	create.Flags().StringVar(&bodyFile, "body-file", "", "read the body from a file")
	create.Flags().StringArrayVar(&platforms, "platform", nil, "target platform:accountId (repeatable)")

	var status string
	list := &cobra.Command{
		Use:   "list",
		Short: "List drafts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := a.draftsStore()
			if err != nil {
				return a.emit(nil, err)
			}
			defer store.Close()
			items, err := store.List(cmd.Context(), status)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(draftTable(items), nil)
		},
	}
	list.Flags().StringVar(&status, "status", "", "filter by status")

	show := &cobra.Command{
		Use:   "show <id>",
		Short: "Show one draft",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := a.draftsStore()
			if err != nil {
				return a.emit(nil, err)
			}
			defer store.Close()
			d, err := store.Get(cmd.Context(), args[0])
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(d, nil)
		},
	}

	var (
		editTitle, editBody, editBodyFile, editStatus, editSchedule string
		editPlatforms                                               []string
	)
	edit := &cobra.Command{
		Use:   "edit <id>",
		Short: "Update a draft's fields",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := a.draftsStore()
			if err != nil {
				return a.emit(nil, err)
			}
			defer store.Close()
			d, err := store.Get(cmd.Context(), args[0])
			if err != nil {
				return a.emit(nil, err)
			}
			if cmd.Flags().Changed("title") {
				d.Title = editTitle
			}
			if editBodyFile != "" {
				data, err := os.ReadFile(editBodyFile)
				if err != nil {
					return a.emit(nil, err)
				}
				d.Body = string(data)
			} else if cmd.Flags().Changed("body") {
				d.Body = editBody
			}
			if cmd.Flags().Changed("status") {
				d.Status = editStatus
			}
			if cmd.Flags().Changed("schedule") {
				d.ScheduledFor = editSchedule
			}
			if len(editPlatforms) > 0 {
				d.Platforms = editPlatforms
			}
			updated, err := store.Update(cmd.Context(), d)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(updated, nil)
		},
	}
	edit.Flags().StringVar(&editTitle, "title", "", "new title")
	edit.Flags().StringVar(&editBody, "body", "", "new body")
	edit.Flags().StringVar(&editBodyFile, "body-file", "", "new body from a file")
	edit.Flags().StringVar(&editStatus, "status", "", "new status")
	edit.Flags().StringVar(&editSchedule, "schedule", "", "scheduled time (RFC3339)")
	edit.Flags().StringArrayVar(&editPlatforms, "platform", nil, "replace targets (platform:accountId)")

	addMedia := &cobra.Command{
		Use:   "add-media <id> <file>",
		Short: "Copy a file into the draft's media directory",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := a.draftsStore()
			if err != nil {
				return a.emit(nil, err)
			}
			defer store.Close()
			d, err := store.AddMedia(cmd.Context(), args[0], args[1])
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(d, nil)
		},
	}

	del := &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a draft and its files",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := a.draftsStore()
			if err != nil {
				return a.emit(nil, err)
			}
			defer store.Close()
			if err := store.Delete(cmd.Context(), args[0]); err != nil {
				return a.emit(nil, err)
			}
			return a.emit(map[string]any{"deleted": true, "id": args[0]}, nil)
		},
	}

	var (
		publishAccounts []string
		publishSchedule string
		publishMedia    []string
		publishTitle    string
	)
	publish := &cobra.Command{
		Use:   "publish <id>",
		Short: "Send a draft to Zernio (scheduled when --schedule is set)",
		Long: `Send a draft to Zernio.

Targets come from the draft's platforms ("platform:accountId") or --account.
Local media must be uploaded first: smc media upload <file> returns a URL you
pass with --media-item.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, err := a.draftsStore()
			if err != nil {
				return a.emit(nil, err)
			}
			defer store.Close()
			d, err := store.Get(cmd.Context(), args[0])
			if err != nil {
				return a.emit(nil, err)
			}
			targets := d.Platforms
			if len(publishAccounts) > 0 {
				targets = publishAccounts
			}
			if publishSchedule != "" {
				d.ScheduledFor = publishSchedule
			}
			if len(targets) == 0 {
				return a.emit(nil, output.New("usage", "draft has no targets: add --platform or --account"))
			}
			var platforms []map[string]any
			for _, t := range targets {
				platform, accountID, ok := strings.Cut(t, ":")
				if !ok {
					return a.emit(nil, output.New("usage", "targets must be platform:accountId, got "+t))
				}
				platforms = append(platforms, map[string]any{
					"platform":      platform,
					"accountId":     accountID,
					"customContent": d.Body,
				})
			}
			body := map[string]any{"platforms": platforms}
			if d.ScheduledFor != "" {
				body["scheduledFor"] = d.ScheduledFor
			}
			if publishTitle != "" {
				body["title"] = publishTitle
			} else if d.Title != "" {
				body["title"] = d.Title
			}
			if len(publishMedia) > 0 {
				body["mediaItems"] = publishMedia
			}
			resp, err := a.call(cmd.Context(), http.MethodPost, "/posts", nil, body)
			if err != nil {
				return a.emit(nil, err)
			}
			var created struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			}
			_ = json.Unmarshal(resp.Body, &created)
			if created.ID != "" {
				d.ZernioPostID = created.ID
				if d.ScheduledFor != "" {
					d.Status = drafts.StatusScheduled
				} else {
					d.Status = drafts.StatusPublished
				}
				if _, err := store.Update(cmd.Context(), d); err != nil {
					return a.emit(nil, err)
				}
			}
			return a.emit(resp.Body, nil)
		},
	}
	publish.Flags().StringArrayVar(&publishAccounts, "account", nil, "override targets (platform:accountId)")
	publish.Flags().StringVar(&publishSchedule, "schedule", "", "scheduled time (RFC3339)")
	publish.Flags().StringArrayVar(&publishMedia, "media-item", nil, "media item URL from smc media upload")
	publish.Flags().StringVar(&publishTitle, "title", "", "override title")

	cmd.AddCommand(create, list, show, edit, addMedia, del, publish)
	return cmd
}
