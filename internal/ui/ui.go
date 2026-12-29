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

// Run starts the TUI and records its preferences when it exits successfully.
func Run(appRef *core.App, startDir string, cfg config.TUIConfig, saved *session.State) error {
	m, err := view.NewModel(appRef, startDir, *saved, cfg, theme.Resolve(cfg.Theme))
	if err != nil {
		return fmt.Errorf("create view: %w", err)
	}
	defer m.Shutdown()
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
	if err != nil {
		return err
	}
	saved.Browser, saved.Lyrics = m.Preferences()
	return nil
}
