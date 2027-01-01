package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

type CacheConfig struct {
	Dir string `toml:"dir" comment:"Base directory where cache files are stored"`
}

// Config is the root configuration object.
type Config struct {
	Audio   AudioConfig   `toml:"audio"`
	MPRIS   MPRISConfig   `toml:"mpris"`
	IPC     IPCConfig     `toml:"ipc"`
	Launch  LaunchConfig  `toml:"launch" comment:"Actions for files passed to tmus on the command line. Both settings accept the following values.\nappend adds files and keeps the current playback state.\nappend-and-play appends files and starts the first new track.\nappend-and-play-if-stopped appends files and starts the first new track only if playback is stopped.\nA paused track or a track that is still opening counts as active.\nreplace replaces the playlist and stops playback.\nreplace-and-play replaces the playlist and starts the first new track.\nA path may be queued even when its file is missing."`
	TUI     TUIConfig     `toml:"tui"`
	Lyrics  LyricsConfig  `toml:"lyrics"`
	Cache   CacheConfig   `toml:"cache"`
	Library LibraryConfig `toml:"library"`
}

// Default returns the default configuration.
func Default() Config {
	return Config{
		Audio: AudioConfig{
			SampleRate:      44100,
			ResampleQuality: 4,
			BufferMs:        100,
		},
		MPRIS: MPRISConfig{
			Enabled: true,
		},
		IPC: IPCConfig{
			SingleInstance: SingleInstanceAuto,
		},
		Launch: LaunchConfig{
			FilesOnStartup: OpenAppendAndPlay,
			FilesOnHandoff: OpenAppend,
		},
		TUI: TUIConfig{
			FPS:             60,
			ArtworkRenderer: "auto",
			BrowserHome: func() string {
				d, _ := os.UserHomeDir()
				return d
			}(),
			Theme: ThemeConfig{Preset: "default"},
		},
		Lyrics: LyricsConfig{
			LrcLib: LrcLibConfig{
				Enabled: false,
				Cache: LrcLibCacheConfig{
					Enabled: true,
				},
			},
		},
		Cache: CacheConfig{
			Dir: func() string {
				d, err := os.UserCacheDir()
				if err != nil {
					d = os.TempDir()
				}
				return filepath.Join(d, "tmus")
			}(),
		},
		Library: LibraryConfig{
			MaxArchiveMemberSize: 512 * 1024 * 1024,
		},
	}
}

// Validate ensures configuration values are sane.
func (c Config) Validate() error {
	if err := c.Audio.Validate(); err != nil {
		return err
	}
	if err := c.IPC.Validate(); err != nil {
		return err
	}
	if err := c.Launch.Validate(); err != nil {
		return err
	}
	if err := c.TUI.Validate(); err != nil {
		return err
	}
	if err := c.Library.Validate(); err != nil {
		return err
	}
	return nil
}

// DefaultPath returns the default config file path.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tmus", "config.toml"), nil
}

// Load reads a TOML config from path and applies TMUS_ environment overrides.
// Missing files return defaults with any environment overrides applied.
func Load(path string) (Config, error) {
	return load(path, os.LookupEnv)
}

func load(path string, lookup envLookup) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return cfg, err
		}
	} else if len(data) > 0 {
		if err := toml.Unmarshal(data, &cfg); err != nil {
			return cfg, err
		}
	}
	if err := applyEnv(&cfg, lookup); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// WriteDefault writes a default config to path.
func WriteDefault(path string, force bool) error {
	if path == "" {
		return fmt.Errorf("config path is empty")
	}
	if !force {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("config file already exists (use --force to overwrite)")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	dir := filepath.Dir(path)
	if dir == "" || dir == "." {
		return fmt.Errorf("config path missing directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := toml.Marshal(Default())
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
