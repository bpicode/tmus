package ui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/bpicode/tmus/internal/app/core"
	"github.com/bpicode/tmus/internal/config"
	"github.com/bpicode/tmus/internal/session"
	"github.com/bpicode/tmus/internal/ui/theme"
	"github.com/bpicode/tmus/internal/ui/view"
)

// Run restores the session, starts the TUI, and saves the resulting state.
func Run(appRef *core.App, startDir string, cfg config.TUIConfig, files []string) error {
	defer appRef.ShutdownAndWait()
	statePath, pathErr := session.DefaultPath()
	saved, err := session.Load(statePath)
	if err != nil {
		saved = session.State{}
	}
	saved.Player.Restore(appRef)
	if err := appRef.OpenFiles(files, config.OpenAppendAndPlay); err != nil {
		return fmt.Errorf("open startup files: %w", err)
	}

	m, err := view.NewModel(appRef, startDir, saved, cfg, theme.Resolve(cfg.Theme))
	if err != nil {
		return fmt.Errorf("create view: %w", err)
	}
	protocol := tea.ImageProtocolAuto
	switch cfg.ArtworkRenderer {
	case "kitty":
		protocol = tea.ImageProtocolKitty
	case "sixel":
		protocol = tea.ImageProtocolSixel
	case "iterm2":
		protocol = tea.ImageProtocolITerm2
	case "blocks":
		protocol = tea.ImageProtocolHalfBlocks
	}
	_, err = tea.NewProgram(m, tea.WithFPS(cfg.FPS), tea.WithImageProtocol(protocol)).Run()
	m.Shutdown()
	appRef.ShutdownAndWait()
	if err != nil {
		return err
	}
	if pathErr != nil {
		return pathErr
	}
	saved.Player = session.PlayerFromState(appRef.State())
	saved.Browser, saved.Lyrics = m.Preferences()
	return session.Save(statePath, saved)
}
