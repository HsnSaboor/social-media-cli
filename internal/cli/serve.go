package cli

import (
	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/config"
	"github.com/HsnSaboor/social-media-cli/internal/server"
)

func newServeCmd(a *App) *cobra.Command {
	var listen string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP service used by n8n and agents",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			password, err := config.ServerPassword(a.Config.Server.PasswordEnv)
			if err != nil {
				return a.emit(nil, err)
			}
			store, err := a.draftsStore()
			if err != nil {
				return a.emit(nil, err)
			}
			defer store.Close()
			if listen == "" {
				listen = a.Config.Server.Listen
			}
			srv := server.New(server.Config{
				Listen:   listen,
				Password: password,
				Profile:  a.Profile,
				Config:   a.Config,
				Drafts:   store,
			})
			if err := srv.Run(); err != nil {
				return a.emit(nil, err)
			}
			return errDone
		},
	}
	cmd.Flags().StringVar(&listen, "listen", "", "address to bind (default from config)")
	return cmd
}
