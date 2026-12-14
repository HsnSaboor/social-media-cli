package cli

import (
	"net/http"

	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/output"
	"github.com/HsnSaboor/social-media-cli/internal/zernio"
)

func newProfilesCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "profiles", Short: "Zernio profiles (containers for connected accounts)"}

	var all bool
	list := &cobra.Command{
		Use:   "list",
		Short: "List Zernio profiles in the workspace",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			q := listQuery(cmd)
			if all {
				items, err := a.gatherRaw(cmd.Context(), "/profiles", q)
				if err != nil {
					return a.emit(nil, err)
				}
				return a.emit(items, nil)
			}
			resp, err := a.call(cmd.Context(), http.MethodGet, "/profiles", q, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			items, ok := rawList(resp.Body)
			if !ok {
				return a.emit(resp.Body, nil)
			}
			profiles := decodeEach[zernio.Profile](items)
			t := output.Table{Headers: []string{"ID", "NAME", "TIMEZONE", "DEFAULT"}}
			for _, p := range profiles {
				def := ""
				if p.IsDefault {
					def = "*"
				}
				t.Rows = append(t.Rows, []string{p.ID, p.Name, p.Timezone, def})
			}
			return a.emit(t, nil)
		},
	}
	list.Flags().Int("limit", 50, "page size")
	list.Flags().String("cursor", "", "pagination cursor")
	list.Flags().BoolVar(&all, "all", false, "fetch every page")

	get := &cobra.Command{
		Use:   "get <profileId>",
		Short: "Show one Zernio profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := a.call(cmd.Context(), http.MethodGet, "/profiles/"+args[0], nil, nil)
			if err != nil {
				return a.emit(nil, err)
			}
			return a.emit(resp.Body, nil)
		},
	}

	cmd.AddCommand(list, get)
	return cmd
}
