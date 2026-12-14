package cli

import (
	"io"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/config"
	"github.com/HsnSaboor/social-media-cli/internal/output"
)

func newWorkspaceCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "workspace", Short: "Manage Zernio workspace profiles"}

	list := &cobra.Command{
		Use:   "list",
		Short: "List configured workspace profiles",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			names := a.Config.ProfileNames()
			creds, err := config.LoadCredentials()
			if err != nil {
				return a.emit(nil, err)
			}
			t := output.Table{Headers: []string{"PROFILE", "BASE URL", "API KEY", "DEFAULT"}}
			for _, name := range names {
				_, p := a.Config.ResolveProfile(name)
				key := ""
				if c, ok := creds.Profiles[name]; ok && c.APIKey != "" {
					key = config.Mask(c.APIKey)
				}
				def := ""
				if name == a.Config.DefaultProfile {
					def = "*"
				}
				t.Rows = append(t.Rows, []string{name, p.BaseURL, key, def})
			}
			sort.Slice(t.Rows, func(i, j int) bool { return t.Rows[i][0] < t.Rows[j][0] })
			return a.emit(t, nil)
		},
	}

	show := &cobra.Command{
		Use:   "show [name]",
		Short: "Show one profile's settings (key masked)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := a.Profile
			if len(args) == 1 {
				name = args[0]
			}
			name, p := a.Config.ResolveProfile(name)
			key, _ := a.Config.APIKey(name, "")
			return a.emit(map[string]any{
				"profile":  name,
				"label":    p.Label,
				"base_url": p.BaseURL,
				"api_key":  config.Mask(key),
				"default":  name == a.Config.DefaultProfile,
			}, nil)
		},
	}

	var keyStdin bool
	add := &cobra.Command{
		Use:   "add <name>",
		Short: "Add or update a workspace profile and its API key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			key := a.APIKey
			if key == "" && keyStdin {
				data, err := io.ReadAll(os.Stdin)
				if err != nil {
					return a.emit(nil, err)
				}
				key = strings.TrimSpace(string(data))
			}
			if key == "" {
				return a.emit(nil, output.New("usage", "provide --api-key or --api-key-stdin"))
			}
			if err := config.SaveAPIKey(name, key); err != nil {
				return a.emit(nil, err)
			}
			if _, ok := a.Config.Profiles[name]; !ok {
				a.Config.Profiles[name] = config.Profile{Label: name}
				if err := a.Config.Save(); err != nil {
					return a.emit(nil, err)
				}
			}
			return a.emit(map[string]any{"profile": name, "api_key": config.Mask(key), "saved": true}, nil)
		},
	}
	add.Flags().BoolVar(&keyStdin, "api-key-stdin", false, "read the API key from stdin")

	remove := &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a profile and its stored key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			delete(a.Config.Profiles, name)
			if err := a.Config.Save(); err != nil {
				return a.emit(nil, err)
			}
			creds, err := config.LoadCredentials()
			if err != nil {
				return a.emit(nil, err)
			}
			delete(creds.Profiles, name)
			if err := config.SaveCredentials(creds); err != nil {
				return a.emit(nil, err)
			}
			return a.emit(map[string]any{"profile": name, "removed": true}, nil)
		},
	}

	verify := &cobra.Command{
		Use:   "verify [name]",
		Short: "Check a key against Zernio and show the workspace identity",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				a.Profile = args[0]
			}
			client, err := a.client()
			if err != nil {
				return a.emit(nil, err)
			}
			resp, err := client.Do(cmd.Context(), http.MethodGet, "/auth/verify", nil, nil, nil)
			if err != nil {
				return a.emit(nil, apiError(err))
			}
			return a.emit(resp.Body, nil)
		},
	}

	cmd.AddCommand(list, show, add, remove, verify)
	return cmd
}
