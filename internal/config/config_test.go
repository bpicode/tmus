package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultConfigHasNoErrors(t *testing.T) {
	cfg := Default()
	err := cfg.Validate()
	assert.NoError(t, err)
}

func TestDefaultConfigValues(t *testing.T) {
	cfg := Default()

	assert.Equal(t, "auto", cfg.TUI.ArtworkRenderer)
	assert.Equal(t, SingleInstanceAuto, cfg.IPC.SingleInstance)
	assert.Equal(t, LaunchConfig{FilesOnStartup: OpenAppendAndPlay, FilesOnHandoff: OpenAppend}, cfg.Launch)
	assert.Equal(t, "default", cfg.TUI.Theme.Preset)
	assert.Equal(t, ByteSize(512*1024*1024), cfg.Library.MaxArchiveMemberSize)
}

func TestLoadAllowsDisablingIPC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	err := os.WriteFile(path, []byte("[ipc]\nsingle_instance = 'off'\n"), 0o600)
	require.NoError(t, err)

	cfg, err := load(path, lookupEnv(nil))
	require.NoError(t, err)
	assert.Equal(t, SingleInstanceOff, cfg.IPC.SingleInstance)
}

func TestLoadAppliesEnvironmentOverridesAfterTOML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	err := os.WriteFile(path, []byte(`
[audio]
sample_rate = 44100

[mpris]
enabled = true

[ipc]
single_instance = "auto"

[launch]
files_on_startup = "replace-and-play"
files_on_handoff = "append-and-play-if-stopped"

[tui]
artwork_renderer = "kitty"

[tui.theme]
preset = "default"

[library]
max_archive_member_size = "512MiB"
`), 0o600)
	require.NoError(t, err)

	cfg, err := load(path, lookupEnv(map[string]string{
		"TMUS_AUDIO_SAMPLE_RATE":               "48000",
		"TMUS_MPRIS_ENABLED":                   "false",
		"TMUS_IPC_SINGLE_INSTANCE":             "off",
		"TMUS_LAUNCH_FILES_ON_HANDOFF":         "replace",
		"TMUS_TUI_ARTWORK_RENDERER":            "blocks",
		"TMUS_TUI_THEME_PRESET":                "catppuccin-latte",
		"TMUS_LIBRARY_MAX_ARCHIVE_MEMBER_SIZE": "1GiB",
	}))
	require.NoError(t, err)
	assert.Equal(t, 48000, cfg.Audio.SampleRate)
	assert.False(t, cfg.MPRIS.Enabled)
	assert.Equal(t, SingleInstanceOff, cfg.IPC.SingleInstance)
	assert.Equal(t, LaunchConfig{FilesOnStartup: OpenReplaceAndPlay, FilesOnHandoff: OpenReplace}, cfg.Launch)
	assert.Equal(t, "blocks", cfg.TUI.ArtworkRenderer)
	assert.Equal(t, "catppuccin-latte", cfg.TUI.Theme.Preset)
	assert.Equal(t, ByteSize(1024*1024*1024), cfg.Library.MaxArchiveMemberSize)
}

func TestLoadAppliesEnvironmentOverridesWithoutConfigFile(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), lookupEnv(map[string]string{
		"TMUS_TUI_THEME_PRESET": "catppuccin-latte",
	}))
	require.NoError(t, err)
	assert.Equal(t, "catppuccin-latte", cfg.TUI.Theme.Preset)
}

func TestLoadRejectsInvalidEnvironmentOverride(t *testing.T) {
	_, err := load(filepath.Join(t.TempDir(), "missing.toml"), lookupEnv(map[string]string{
		"TMUS_AUDIO_SAMPLE_RATE": "fast",
	}))
	require.Error(t, err)
	assert.ErrorContains(t, err, "TMUS_AUDIO_SAMPLE_RATE")
}

func TestEnvironmentOverridesUseTMUSPrefix(t *testing.T) {
	cfg, err := load(filepath.Join(t.TempDir(), "missing.toml"), lookupEnv(map[string]string{
		"TUI_THEME_PRESET": "catppuccin-latte",
	}))
	require.NoError(t, err)
	assert.Equal(t, "default", cfg.TUI.Theme.Preset)
}

func TestSingleInstanceModeValidation(t *testing.T) {
	for _, mode := range []SingleInstanceMode{
		SingleInstanceAuto,
		SingleInstanceUnixSocket,
		SingleInstanceOff,
	} {
		t.Run(string(mode), func(t *testing.T) {
			cfg := Default()
			cfg.IPC.SingleInstance = mode
			assert.NoError(t, cfg.Validate())
		})
	}

	cfg := Default()
	cfg.IPC.SingleInstance = "magic"
	assert.ErrorContains(t, cfg.Validate(), "ipc.single_instance")
}

func TestArtworkRendererValidation(t *testing.T) {
	for _, renderer := range []string{"auto", "kitty", "sixel", "iterm2", "blocks", "none"} {
		t.Run(renderer, func(t *testing.T) {
			cfg := Default()
			cfg.TUI.ArtworkRenderer = renderer
			assert.NoError(t, cfg.Validate())
		})
	}

	cfg := Default()
	cfg.TUI.ArtworkRenderer = "unsupported"
	assert.ErrorContains(t, cfg.Validate(), "tui.artwork_renderer")
}

func TestLaunchActionValidation(t *testing.T) {
	for _, action := range []OpenAction{OpenAppend, OpenAppendAndPlay, OpenAppendAndPlayIfStopped, OpenReplace, OpenReplaceAndPlay} {
		t.Run(string(action), func(t *testing.T) {
			cfg := Default()
			cfg.Launch = LaunchConfig{FilesOnStartup: action, FilesOnHandoff: action}
			assert.NoError(t, cfg.Validate())
		})
	}

	cfg := Default()
	cfg.Launch.FilesOnStartup = "unsupported"
	assert.ErrorContains(t, cfg.Validate(), "launch.files_on_startup")

	cfg = Default()
	cfg.Launch.FilesOnHandoff = ""
	assert.ErrorContains(t, cfg.Validate(), "launch.files_on_handoff")
}

func TestLoadIgnoresLegacyArtworkAspect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(path, []byte("[tui]\nartwork_aspect = 1.5\nartwork_renderer = 'blocks'\n"), 0o600))
	cfg, err := load(path, lookupEnv(map[string]string{"TMUS_TUI_ARTWORK_ASPECT": "unused"}))
	require.NoError(t, err)
	assert.NoError(t, cfg.Validate())
	assert.Equal(t, "blocks", cfg.TUI.ArtworkRenderer)
}

func TestLibraryMaxArchiveMemberSizeValidation(t *testing.T) {
	for _, value := range []ByteSize{1, 512 * 1000 * 1000, 512 * 1024 * 1024} {
		t.Run(value.format(), func(t *testing.T) {
			cfg := Default()
			cfg.Library.MaxArchiveMemberSize = value
			assert.NoError(t, cfg.Validate())
		})
	}

	for _, value := range []ByteSize{0, -1} {
		t.Run(value.format(), func(t *testing.T) {
			cfg := Default()
			cfg.Library.MaxArchiveMemberSize = value
			assert.ErrorContains(t, cfg.Validate(), "library.max_archive_member_size")
		})
	}
}

func TestWriteAndRead(t *testing.T) {
	tempDir := t.TempDir()
	tmpFilePath := filepath.Join(tempDir, "config.toml")

	err := WriteDefault(tmpFilePath, false)
	require.NoError(t, err)

	loaded, err := load(tmpFilePath, lookupEnv(nil))
	require.NoError(t, err)
	assert.Equal(t, Default(), loaded)
}

func TestWriteDefaultIncludesLibraryConfig(t *testing.T) {
	tempDir := t.TempDir()
	tmpFilePath := filepath.Join(tempDir, "config.toml")

	err := WriteDefault(tmpFilePath, false)
	require.NoError(t, err)

	data, err := os.ReadFile(tmpFilePath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "[library]")
	assert.Contains(t, string(data), `max_archive_member_size = '512MiB'`)
	assert.Contains(t, string(data), "[ipc]")
	assert.Contains(t, string(data), "single_instance = 'auto'")
	assert.Contains(t, string(data), "[launch]")
	assert.Contains(t, string(data), "files_on_startup = 'append-and-play'")
	assert.Contains(t, string(data), "files_on_handoff = 'append'")
	assert.Contains(t, string(data), "[tui.theme]")
	assert.Contains(t, string(data), "preset = 'default'")
	assert.NotContains(t, string(data), "primary =")
}

func TestDefaultPath(t *testing.T) {
	path, err := DefaultPath()
	assert.NoError(t, err)
	assert.Contains(t, path, "tmus")
	assert.Contains(t, path, "config.toml")
}
