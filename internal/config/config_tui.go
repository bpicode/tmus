package config

import "errors"

type TUIConfig struct {
	FPS             int         `toml:"FPS" comment:"Frames per second for the terminal UI (1-120)."`
	ArtworkRenderer string      `toml:"artwork_renderer" comment:"Album artwork renderer. auto detects terminal support. kitty, sixel, iterm2, and blocks force a renderer. none hides artwork."`
	BrowserHome     string      `toml:"browser_home" comment:"Default directory of music browser"`
	Theme           ThemeConfig `toml:"theme"`
}

// Validate ensures TUI settings are sane.
func (c TUIConfig) Validate() error {
	switch c.ArtworkRenderer {
	case "auto", "kitty", "sixel", "iterm2", "blocks", "none":
	default:
		return errors.New("tui.artwork_renderer must be one of auto, kitty, sixel, iterm2, blocks, none")
	}
	return nil
}

type ThemeConfig struct {
	Preset     string `toml:"preset" comment:"Built-in theme preset."`
	Primary    string `toml:"primary,omitempty" comment:"Override the main accent color (e.g., highlighting selected items)."`
	Secondary  string `toml:"secondary,omitempty" comment:"Override the secondary accent color (e.g., search highlights, minor elements)."`
	Muted      string `toml:"muted,omitempty" comment:"Override faded or dimmed text."`
	Highlight  string `toml:"highlight,omitempty" comment:"Override the highlight color."`
	Info       string `toml:"info,omitempty" comment:"Override info indications."`
	Danger     string `toml:"danger,omitempty" comment:"Override danger indications."`
	Warning    string `toml:"warning,omitempty" comment:"Override warning indications."`
	Working    string `toml:"working,omitempty" comment:"Override working indications."`
	Background string `toml:"background,omitempty" comment:"Override the background color; use 'terminal' for the terminal default."`
	Foreground string `toml:"foreground,omitempty" comment:"Override the foreground color; use 'terminal' for the terminal default."`
	Border     string `toml:"border,omitempty" comment:"Override the border style: 'rounded', 'normal', 'ascii', 'block', 'double', 'thick', 'hidden', 'markdown'."`
}
