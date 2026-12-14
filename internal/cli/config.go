package cli

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/config"
)

func newConfigCmd(a *App) *cobra.Command {
	cmd := &cobra.Command{Use: "config", Short: "Inspect and initialise configuration"}

	path := &cobra.Command{
		Use:   "path",
		Short: "Show config, credentials, data and drafts paths",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.emit(map[string]string{
				"config":      config.ConfigPath(),
				"credentials": config.CredentialsPath(),
				"data":        config.DataDir(),
				"cache":       config.CacheDir(),
				"drafts":      a.DraftsDir,
				"db":          a.DBPath,
			}, nil)
		},
	}

	show := &cobra.Command{
		Use:   "show",
		Short: "Show the parsed configuration (never secrets)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.emit(a.Config, nil)
		},
	}

	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Create config.toml if it does not exist",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := os.Stat(config.ConfigPath()); err == nil {
				return a.emit(map[string]any{"created": false, "path": config.ConfigPath()}, nil)
			}
			if err := os.MkdirAll(config.ConfigDir(), 0o755); err != nil {
				return a.emit(nil, err)
			}
			if err := a.Config.Save(); err != nil {
				return a.emit(nil, err)
			}
			return a.emit(map[string]any{"created": true, "path": config.ConfigPath()}, nil)
		},
	}

	cmd.AddCommand(path, show, initCmd)
	return cmd
}
