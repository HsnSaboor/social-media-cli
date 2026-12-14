// Command smc-serve runs the HTTP service without the CLI wrapper.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/HsnSaboor/social-media-cli/internal/config"
	"github.com/HsnSaboor/social-media-cli/internal/drafts"
	"github.com/HsnSaboor/social-media-cli/internal/server"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "smc-serve:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	password, err := config.ServerPassword(cfg.Server.PasswordEnv)
	if err != nil {
		return err
	}
	store, err := drafts.Open(cfg.DraftsDir, filepath.Join(config.DataDir(), "drafts.db"))
	if err != nil {
		return err
	}
	defer store.Close()
	srv := server.New(server.Config{
		Listen:   cfg.Server.Listen,
		Password: password,
		Config:   cfg,
		Drafts:   store,
	})
	return srv.Run()
}
