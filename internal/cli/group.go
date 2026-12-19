package cli

import (
	"sort"

	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/output"
)

// newGroupCmd manages named sets of workspace profiles. One group is one
// logical Zernio account even when several workspaces sit behind it.
func newGroupCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "group", Short: "Named sets of workspace profiles (one logical account)"}

	list := &cobra.Command{
		Use:   "list",
		Short: "List groups",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			t := output.Table{Headers: []string{"GROUP", "PROFILES"}}
			names := make([]string, 0, len(a.Config.Groups))
			for name := range a.Config.Groups {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				t.Rows = append(t.Rows, []string{name, joinComma(a.Config.Groups[name])})
			}
			return a.emit(t, nil)
		},
	}

	show := &cobra.Command{
		Use:   "show <name>",
		Short: "Show one group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profiles, ok := a.Config.Groups[args[0]]
			if !ok {
				return a.emit(nil, output.New("not_found", "group "+args[0]+" does not exist"))
			}
			return a.emit(map[string]any{"group": args[0], "profiles": profiles}, nil)
		},
	}

	var profiles []string
	add := &cobra.Command{
		Use:   "add <name>",
		Short: "Create or replace a group from --profile flags",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if len(profiles) == 0 {
				return a.emit(nil, output.New("usage", "pass at least one --profile"))
			}
			for _, p := range profiles {
				if _, ok := a.Config.Profiles[p]; !ok {
					return a.emit(nil, output.New("usage", "unknown profile "+p))
				}
			}
			if a.Config.Groups == nil {
				a.Config.Groups = map[string][]string{}
			}
			a.Config.Groups[name] = profiles
			if err := a.Config.Save(); err != nil {
				return a.emit(nil, err)
			}
			return a.emit(map[string]any{"group": name, "profiles": profiles}, nil)
		},
	}
	add.Flags().StringArrayVar(&profiles, "profile", nil, "workspace profile (repeatable)")

	remove := &cobra.Command{
		Use:   "remove <name>",
		Short: "Delete a group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, ok := a.Config.Groups[args[0]]; !ok {
				return a.emit(nil, output.New("not_found", "group "+args[0]+" does not exist"))
			}
			delete(a.Config.Groups, args[0])
			if err := a.Config.Save(); err != nil {
				return a.emit(nil, err)
			}
			return a.emit(map[string]any{"removed": args[0]}, nil)
		},
	}

	cmd.AddCommand(list, show, add, remove)
	return cmd
}

func joinComma(items []string) string {
	out := ""
	for i, item := range items {
		if i > 0 {
			out += ", "
		}
		out += item
	}
	return out
}
