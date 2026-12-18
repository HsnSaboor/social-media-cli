package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/HsnSaboor/social-media-cli/internal/output"
	"github.com/HsnSaboor/social-media-cli/internal/zernio"
)

// call performs one Zernio request, mapping errors to the CLI contract.
func (a *App) call(ctx context.Context, method, path string, q url.Values, body any) (*zernio.Response, error) {
	client, err := a.client()
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(ctx, method, path, q, body, nil)
	if err != nil {
		return nil, apiError(err)
	}
	return resp, nil
}

// gatherRaw walks every page and keeps each list element verbatim, so the
// aggregated output loses no fields the API sent.
func (a *App) gatherRaw(ctx context.Context, path string, q url.Values) ([]json.RawMessage, error) {
	client, err := a.client()
	if err != nil {
		return nil, err
	}
	var out []json.RawMessage
	err = client.Paginate(ctx, path, q, func(raw json.RawMessage) error {
		items, ok := rawList(raw)
		if !ok {
			return output.New("server", "unrecognised list shape from "+path)
		}
		out = append(out, items...)
		return nil
	})
	if err != nil {
		return nil, apiError(err)
	}
	return out, nil
}

func rawList(raw json.RawMessage) ([]json.RawMessage, bool) {
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr, true
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, false
	}
	for _, key := range []string{"data", "items", "results", "accounts", "posts", "profiles", "webhooks", "messages", "conversations", "comments", "queues", "contacts"} {
		if v, ok := obj[key]; ok {
			if err := json.Unmarshal(v, &arr); err == nil {
				return arr, true
			}
		}
	}
	return nil, false
}

// redactSecret hides a signing secret returned by webhook creation unless the
// caller explicitly asked for it.
func redactSecret(raw json.RawMessage, keep bool) json.RawMessage {
	if keep {
		return raw
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return raw
	}
	if _, ok := obj["secret"]; !ok {
		return raw
	}
	obj["secret"] = "*** redacted (use --show-secret and redirect to a file)"
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return out
}

func decodeEach[T any](items []json.RawMessage) []T {
	out := make([]T, 0, len(items))
	for _, raw := range items {
		var v T
		if err := json.Unmarshal(raw, &v); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func listQuery(cmd *cobra.Command, drop ...string) url.Values {
	q := url.Values{}
	// Persistent flags are global to the CLI, not Zernio query parameters.
	global := map[string]bool{"all": true, "json": true, "profile": true, "api-key": true, "quiet": true, "verbose": true, "drafts-dir": true, "db": true}
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if global[f.Name] || contains(drop, f.Name) {
			return
		}
		q.Set(f.Name, f.Value.String())
	})
	return q
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func newAccountsCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "accounts", Short: "Connected channels"}

	var all bool
	list := &cobra.Command{
		Use:   "list",
		Short: "List connected accounts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			q := listQuery(cmd)
			if all {
				items, err := a.gatherRaw(cmd.Context(), "/accounts", q)
				if err != nil {
					return a.emit(nil, err)
				}
				return a.emit(items, nil)
			}
			resp, err := a.call(cmd.Context(), http.MethodGet, "/accounts", q, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			items, ok := rawList(resp.Body)
			if !ok {
				return a.emit(resp.Body, nil)
			}
			accounts := decodeEach[zernio.Account](items)
			t := output.Table{Headers: []string{"ID", "PLATFORM", "USERNAME", "PROFILE", "STATUS"}}
			for _, acc := range accounts {
				t.Rows = append(t.Rows, []string{acc.ID, acc.Platform, acc.Username, acc.ProfileID, acc.Status})
			}
			return a.emit(t, nil)
		},
	}
	list.Flags().Int("limit", 50, "page size")
	list.Flags().String("cursor", "", "pagination cursor")
	list.Flags().String("profile-id", "", "filter by Zernio profile id")
	list.Flags().BoolVar(&all, "all", false, "fetch every page")

	get := &cobra.Command{
		Use:   "get <accountId>",
		Short: "Show one connected account",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodGet, "/accounts/"+args[0], nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	cmd.AddCommand(list, get)
	return cmd
}

func newPostsCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "posts", Short: "Create, schedule and inspect posts"}

	var all bool
	list := &cobra.Command{
		Use:   "list",
		Short: "List posts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			q := listQuery(cmd)
			if all {
				items, err := a.gatherRaw(cmd.Context(), "/posts", q)
				if err != nil {
					return a.emit(nil, err)
				}
				return a.emit(items, nil)
			}
			resp, err := a.call(cmd.Context(), http.MethodGet, "/posts", q, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			items, ok := rawList(resp.Body)
			if !ok {
				return a.emit(resp.Body, nil)
			}
			posts := decodeEach[zernio.Post](items)
			t := output.Table{Headers: []string{"ID", "STATUS", "PLATFORMS", "SCHEDULED", "TITLE"}}
			for _, p := range posts {
				var plats []string
				for _, pp := range p.Platforms {
					plats = append(plats, pp.Platform)
				}
				t.Rows = append(t.Rows, []string{p.ID, p.Status, strings.Join(plats, ","), p.ScheduledFor, p.Title})
			}
			return a.emit(t, nil)
		},
	}
	list.Flags().Int("limit", 25, "page size")
	list.Flags().String("cursor", "", "pagination cursor")
	list.Flags().String("status", "", "filter by status")
	list.Flags().String("account-id", "", "filter by account")
	list.Flags().String("profile-id", "", "filter by Zernio profile")
	list.Flags().BoolVar(&all, "all", false, "fetch every page")

	get := &cobra.Command{
		Use:   "get <postId>",
		Short: "Show one post",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodGet, "/posts/"+args[0], nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	var (
		file, text, schedule, timezone, title, visibility string
		accounts, media                                   []string
	)
	create := &cobra.Command{
		Use:   "create",
		Short: "Create a post from a JSON body or convenience flags",
		Long: `Create a post.

With --file the JSON is sent verbatim (the authoritative API shape):

  smc posts create --file post.json

Convenience flags map onto documented fields only:

  smc posts create --account instagram:acc_123 --text "hello" --schedule 2026-12-20T10:00:00+05:00`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{}
			if file != "" {
				raw, err := os.ReadFile(file)
				if err != nil {
					return a.emit(nil, err)
				}
				if err := json.Unmarshal(raw, &body); err != nil {
					return a.emit(nil, output.Wrap(err, "usage", "invalid JSON in "+file))
				}
			}
			if len(accounts) > 0 {
				var platforms []map[string]any
				for _, acct := range accounts {
					platform, accountID, ok := strings.Cut(acct, ":")
					if !ok {
						return a.emit(nil, output.New("usage", "--account expects platform:accountId"))
					}
					entry := map[string]any{"platform": platform, "accountId": accountID}
					if text != "" {
						entry["customContent"] = text
					}
					platforms = append(platforms, entry)
				}
				body["platforms"] = platforms
			} else if text != "" {
				return a.emit(nil, output.New("usage", "--text needs at least one --account platform:accountId"))
			}
			if schedule != "" {
				body["scheduledFor"] = schedule
			}
			if timezone != "" {
				body["timezone"] = timezone
			}
			if title != "" {
				body["title"] = title
			}
			if visibility != "" {
				body["visibility"] = visibility
			}
			if len(media) > 0 {
				// The API takes media items as objects ({url, type?}), not bare URLs.
				items := make([]map[string]any, 0, len(media))
				for _, m := range media {
					items = append(items, map[string]any{"url": m})
				}
				body["mediaItems"] = items
			}
			if len(body) == 0 {
				return a.emit(nil, output.New("usage", "nothing to create: pass --file or --account/--text"))
			}
			resp, err := a.call(cmd.Context(), http.MethodPost, "/posts", nil, body)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}
	create.Flags().StringVar(&file, "file", "", "JSON request body (authoritative)")
	create.Flags().StringVar(&text, "text", "", "post text (per-platform customContent)")
	create.Flags().StringArrayVar(&accounts, "account", nil, "destination platform:accountId (repeatable)")
	create.Flags().StringVar(&schedule, "schedule", "", "RFC3339 time, in --timezone when no offset")
	create.Flags().StringVar(&timezone, "timezone", "", "IANA timezone for a naive --schedule")
	create.Flags().StringVar(&title, "title", "", "internal title")
	create.Flags().StringVar(&visibility, "visibility", "", "public|private|unlisted")
	create.Flags().StringArrayVar(&media, "media", nil, "media item (repeatable)")

	del := &cobra.Command{
		Use:   "delete <postId>",
		Short: "Delete a post",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodDelete, "/posts/"+args[0], nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	retry := &cobra.Command{
		Use:   "retry <postId>",
		Short: "Retry failed destinations of a post",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodPost, "/posts/"+args[0]+"/retries", nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	var updateFile string
	update := &cobra.Command{
		Use:   "update <postId>",
		Short: "Update a post from a JSON body",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if updateFile == "" {
				return a.emit(nil, output.New("usage", "--file is required"))
			}
			raw, err := os.ReadFile(updateFile)
			if err != nil {
				return a.emit(nil, err)
			}
			resp, err := a.call(cmd.Context(), http.MethodPatch, "/posts/"+args[0], nil, raw)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}
	update.Flags().StringVar(&updateFile, "file", "", "JSON request body")

	cmd.AddCommand(list, get, create, update, del, retry)
	return cmd
}

func newMediaCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "media", Short: "Upload media"}
	upload := &cobra.Command{
		Use:   "upload <file>",
		Short: "Upload a file through Zernio's presigned upload flow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := a.client()
			if err != nil {
				return a.emit(nil, err)
			}
			up, err := client.UploadMedia(cmd.Context(), args[0])
			if err != nil {
				return a.emit(nil, apiError(err))
			}
			return a.emit(map[string]any{"upload_id": up.UploadID, "url": up.URL}, nil)
		},
	}
	cmd.AddCommand(upload)
	return cmd
}

func newMessagesCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "messages", Short: "Conversations and direct messages"}

	var account string
	list := &cobra.Command{
		Use:   "conversations",
		Short: "List conversations",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			q := url.Values{}
			if account != "" {
				q.Set("accountId", account)
			}
			resp, err := a.call(cmd.Context(), http.MethodGet, "/conversations", q, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}
	list.Flags().StringVar(&account, "account", "", "filter by account id")

	thread := &cobra.Command{
		Use:   "thread <conversationId>",
		Short: "Show messages in a conversation",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodGet, "/conversations/"+args[0]+"/messages", nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	var (
		conversation, acct, to, toUsername, text string
	)
	send := &cobra.Command{
		Use:   "send",
		Short: "Send a direct message",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{"text": text}
			switch {
			case conversation != "":
				body["conversationId"] = conversation
			case acct != "" && to != "":
				body["accountId"] = acct
				body["to"] = to
			case acct != "" && toUsername != "":
				body["accountId"] = acct
				body["toUsername"] = toUsername
			default:
				return a.emit(nil, output.New("usage", "pass --conversation, or --account with --to/--to-username"))
			}
			resp, err := a.call(cmd.Context(), http.MethodPost, "/messages", nil, body)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}
	send.Flags().StringVar(&conversation, "conversation", "", "conversation id")
	send.Flags().StringVar(&acct, "account", "", "sending account id")
	send.Flags().StringVar(&to, "to", "", "recipient id")
	send.Flags().StringVar(&toUsername, "to-username", "", "recipient handle")
	send.Flags().StringVar(&text, "text", "", "message text")
	_ = send.MarkFlagRequired("text")

	cmd.AddCommand(list, thread, send)
	return cmd
}

func newCommentsCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "comments", Short: "Comments and replies"}

	var account, post string
	list := &cobra.Command{
		Use:   "list",
		Short: "List comments",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			q := url.Values{}
			if account != "" {
				q.Set("accountId", account)
			}
			if post != "" {
				q.Set("postId", post)
			}
			resp, err := a.call(cmd.Context(), http.MethodGet, "/comments", q, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}
	list.Flags().StringVar(&account, "account", "", "filter by account id")
	list.Flags().StringVar(&post, "post", "", "filter by post id")

	var replyText string
	reply := &cobra.Command{
		Use:   "reply <commentId>",
		Short: "Reply publicly to a comment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodPost, "/comments/"+args[0]+"/replies", nil, map[string]any{"text": replyText})
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}
	reply.Flags().StringVar(&replyText, "text", "", "reply text")
	_ = reply.MarkFlagRequired("text")

	private := &cobra.Command{
		Use:   "private-reply <commentId>",
		Short: "Send a private reply (DM) to a commenter",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodPost, "/comments/"+args[0]+"/private-replies", nil, map[string]any{"text": replyText})
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}
	private.Flags().StringVar(&replyText, "text", "", "message text")
	_ = private.MarkFlagRequired("text")

	cmd.AddCommand(list, reply, private)
	return cmd
}

func newWebhooksCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "webhooks", Short: "Manage Zernio webhook endpoints"}

	list := &cobra.Command{
		Use:   "list",
		Short: "List webhook endpoints",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodGet, "/webhooks", nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	var (
		targetURL string
		name      string
		events    []string
		profiles  []string
		accounts  []string
		noRedact  bool
	)
	create := &cobra.Command{
		Use:   "create",
		Short: "Create a webhook endpoint",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if name == "" {
				name = "smc " + a.Profile
			}
			body := map[string]any{"url": targetURL, "events": events, "name": name}
			if len(profiles) > 0 {
				body["profileIds"] = profiles
			}
			if len(accounts) > 0 {
				body["accountIds"] = accounts
			}
			resp, err := a.call(cmd.Context(), http.MethodPost, "/webhooks", nil, body)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(redactSecret(resp.Body, noRedact), nil)
		},
	}
	create.Flags().StringVar(&targetURL, "url", "", "delivery URL")
	create.Flags().StringVar(&name, "name", "", "endpoint name (default: smc <profile>)")
	create.Flags().StringArrayVar(&events, "event", nil, "subscribed event (repeatable, e.g. post.published)")
	create.Flags().StringArrayVar(&profiles, "profile-id", nil, "filter by profile id (repeatable)")
	create.Flags().StringArrayVar(&accounts, "account-id", nil, "filter by account id (repeatable)")
	create.Flags().BoolVar(&noRedact, "show-secret", false, "print the signing secret returned on create (redirect it, never paste it)")
	_ = create.MarkFlagRequired("url")

	del := &cobra.Command{
		Use:   "delete <webhookId>",
		Short: "Delete a webhook endpoint",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodDelete, "/webhooks/"+args[0], nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	test := &cobra.Command{
		Use:   "test <webhookId>",
		Short: "Send a test delivery",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodPost, "/webhooks/"+args[0]+"/tests", nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	deliveries := &cobra.Command{
		Use:   "deliveries [webhookId]",
		Short: "List recent deliveries",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "/webhook-deliveries"
			if len(args) == 1 {
				path = "/webhooks/" + args[0] + "/deliveries"
			}
			resp, err := a.call(cmd.Context(), http.MethodGet, path, nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	cmd.AddCommand(list, create, del, test, deliveries)
	return cmd
}
