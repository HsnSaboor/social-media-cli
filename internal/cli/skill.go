package cli

import (
	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/output"
	"github.com/HsnSaboor/social-media-cli/internal/skilldoc"
	"github.com/HsnSaboor/social-media-cli/internal/version"
)

func newSkillCmd(a *App) *cobra.Command {
	var format string
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Machine-readable documentation of this CLI for agents",
		Long: `Print the whole command tree, exit codes and output contract.

  smc skill            # markdown
  smc skill --format json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			doc := skilldoc.Build(cmd.Root(), version.Version)
			switch format {
			case "json":
				return a.emit(doc, nil)
			case "md", "markdown":
				return a.emit(output.Text(skilldoc.Markdown(doc)), nil)
			default:
				return a.emit(nil, output.New("usage", "unknown --format "+format+": use md or json"))
			}
		},
	}
	cmd.Flags().StringVar(&format, "format", "md", "md|json")
	return cmd
}
