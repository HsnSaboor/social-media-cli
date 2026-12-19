// Package cli implements the smc command tree.
package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/HsnSaboor/social-media-cli/internal/config"
	"github.com/HsnSaboor/social-media-cli/internal/output"
	"github.com/HsnSaboor/social-media-cli/internal/version"
	"github.com/HsnSaboor/social-media-cli/internal/zernio"
)

var errDone = errors.New("command finished")

type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("exit %d", e.code) }

// App carries the state shared by every command.
type App struct {
	Config    *config.File
	Writer    *output.Writer
	Profile   string
	APIKey    string
	JSON      bool
	Quiet     bool
	Verbose   bool
	DraftsDir string
	DBPath    string
}

// NewApp builds an App with default streams.
func NewApp() *App {
	a := &App{Writer: output.NewWriter(os.Stdout, os.Stderr)}
	a.Writer.Version = version.Version
	return a
}

// Execute runs the command tree and returns the process exit code.
func Execute() int {
	a := NewApp()
	root := NewRoot(a)
	err := root.Execute()
	switch {
	case err == nil, errors.Is(err, errDone):
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.code
	}
	return a.Writer.Emit(nil, err)
}

// emit prints one result and ends the command.
func (a *App) emit(data any, err error) error {
	code := a.Writer.Emit(data, err)
	if code == 0 {
		return errDone
	}
	return &exitError{code: code}
}

func (a *App) setup(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	a.Config = cfg
	if a.Profile == "" {
		a.Profile = cfg.DefaultProfile
	}
	a.Writer.Profile = a.Profile
	a.Writer.Quiet = a.Quiet
	a.Writer.JSON = a.JSON || !output.IsTerminal(os.Stdout)
	if a.DraftsDir == "" {
		a.DraftsDir = cfg.DraftsDir
	}
	if a.DBPath == "" {
		a.DBPath = filepath.Join(config.DataDir(), "drafts.db")
	}
	return nil
}

func (a *App) client() (*zernio.Client, error) {
	name, p := a.Config.ResolveProfile(a.Profile)
	key, err := a.Config.APIKey(name, a.APIKey)
	if err != nil {
		return nil, output.Wrap(err, "auth", "missing API key")
	}
	return &zernio.Client{BaseURL: p.BaseURL, APIKey: key}, nil
}

// apiError maps a Zernio error to the CLI error contract.
func apiError(err error) error {
	if err == nil {
		return nil
	}
	ze, ok := zernio.AsError(err)
	if !ok {
		return err
	}
	code := "server"
	switch {
	case ze.IsAuth():
		code = "auth"
	case ze.IsNotFound():
		code = "not_found"
	case ze.IsRateLimited():
		code = "rate_limited"
	case ze.IsNetwork():
		code = "network"
	case ze.Status >= 500:
		code = "server"
	case ze.Status >= 400:
		code = "usage"
	}
	oe := output.New(code, ze.Message)
	if ze.RequestID != "" {
		oe.Detail("request_id", ze.RequestID)
	}
	if ze.IsAuth() {
		oe.Hintf("Check the API key for profile %q.", ze.Code)
	}
	return oe
}

// NewRoot builds the command tree.
func NewRoot(a *App) *cobra.Command {
	root := &cobra.Command{
		Use:               "smc",
		Short:             "One interface for every Zernio workspace",
		Long:              "smc merges every Zernio workspace key into one CLI, and manages local drafts.",
		Version:           version.Version,
		SilenceUsage:      true,
		SilenceErrors:     true,
		PersistentPreRunE: a.setup,
	}
	pf := root.PersistentFlags()
	pf.StringVar(&a.Profile, "profile", "", "workspace profile (default from config)")
	pf.StringVar(&a.APIKey, "api-key", "", "Zernio API key (overrides config)")
	pf.BoolVar(&a.JSON, "json", false, "force JSON envelope output")
	pf.BoolVar(&a.Quiet, "quiet", false, "suppress human diagnostics")
	pf.BoolVar(&a.Verbose, "verbose", false, "verbose diagnostics")
	pf.StringVar(&a.DraftsDir, "drafts-dir", "", "drafts directory")
	pf.StringVar(&a.DBPath, "db", "", "drafts database path")

	root.AddCommand(
		newWorkspaceCmd(a),
		newGroupCmd(a),
		newAnalyticsCmd(a),
		newProfilesCmd(a),
		newAccountsCmd(a),
		newPostsCmd(a),
		newMediaCmd(a),
		newMessagesCmd(a),
		newCommentsCmd(a),
		newWebhooksCmd(a),
		newEventsCmd(a),
		newDraftsCmd(a),
		newAPICmd(a),
		newSkillCmd(a),
		newConfigCmd(a),
		newServeCmd(a),
	)
	return root
}
