package cmd

import (
	"errors"
	"fmt"

	"github.com/bpicode/tmus/internal/app/core"
	"github.com/bpicode/tmus/internal/config"
	"github.com/bpicode/tmus/internal/integration/ipc"
	"github.com/bpicode/tmus/internal/integration/mpris"
	"github.com/bpicode/tmus/internal/session"
	"github.com/bpicode/tmus/internal/ui"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "tmus [files...]",
	Short: "Terminal music player",
	Args:  cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		startDir, _ := cmd.Flags().GetString("dir")
		cfg, err := loadConfig(cmd)
		if err != nil {
			return err
		}
		ipcSession, err := ipc.Open(cfg.IPC, args)
		if err != nil {
			return err
		}
		if ipcSession.Handled() {
			return nil
		}
		return runPlayer(cfg, ipcSession, startDir, args)
	},
}

func runPlayer(cfg config.Config, ipcSession *ipc.Session, startDir string, files []string) (err error) {
	// Keep the single-instance endpoint claimed until the saved state is written.
	defer collectErr(&err, "ipc", ipcSession.Close)

	app := core.New(cfg)
	statePath, pathErr := session.DefaultPath()
	saved, loadErr := session.Load(statePath)
	if loadErr != nil {
		saved = session.State{}
	}
	var saveState bool
	defer func() {
		app.ShutdownAndWait()
		if saveState {
			collectErr(&err, "save state", func() error {
				if pathErr != nil {
					return pathErr
				}
				saved.Player = session.PlayerFromState(app.State())
				return session.Save(statePath, saved)
			})
		}
	}()

	saved.Player.Restore(app)
	if err := app.OpenFiles(files, cfg.Launch.FilesOnStartup); err != nil {
		return fmt.Errorf("open startup files: %w", err)
	}
	if err := ipcSession.Serve(func(paths []string) error {
		return app.OpenFiles(paths, cfg.Launch.FilesOnHandoff)
	}); err != nil {
		return fmt.Errorf("serve ipc: %w", err)
	}
	if cfg.MPRIS.Enabled {
		if mprisSvc, _ := mpris.Start(app); mprisSvc != nil {
			defer collectErr(&err, "mpris", mprisSvc.Close)
		}
	}
	if err := ui.Run(app, startDir, cfg.TUI, &saved); err != nil {
		return fmt.Errorf("ui: %w", err)
	}
	saveState = true
	return nil
}

func collectErr(dst *error, label string, f func() error) {
	if err := f(); err != nil {
		*dst = errors.Join(*dst, fmt.Errorf("%s: %w", label, err))
	}
}

// Execute runs the root command.
func Execute() {
	err := rootCmd.Execute()
	cobra.CheckErr(err)
}

func init() {
	addConfigFlags(rootCmd)
	rootCmd.Flags().StringP("dir", "d", "", "starting directory for the file browser")
}
