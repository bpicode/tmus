package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bpicode/tmus/internal/app/core"
	"github.com/bpicode/tmus/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRestoreAndSaveLegacyPlayerState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.toml")
	const legacy = `
focus = "browser"

[browser]
cwd = "/music"
hidden = true

[lyrics]
follow_line = true

[player]
volume = 37
queue_mode = "repeat-all"
playing = 1
cursor = -1

[[player.playlist]]
path = "/music/one.flac"
name = "One"

[[player.playlist]]
path = "/music/two.flac"
name = "Two"
`
	require.NoError(t, os.WriteFile(path, []byte(legacy), 0o600))
	saved, err := Load(path)
	require.NoError(t, err)
	app := core.New(config.Default())
	t.Cleanup(app.ShutdownAndWait)
	saved.Player.Restore(app)
	state := app.State()
	assert.Equal(t, 37, state.Volume)
	assert.Equal(t, core.QueueModeRepeatAll, state.QueueMode)
	assert.Equal(t, 1, state.Cursor)
	assert.Equal(t, -1, state.Playing)
	assert.Equal(t, core.PlaybackStopped, state.Playback.State)

	app.SetVolume(42)
	saved.Player = PlayerFromState(app.State())
	require.NoError(t, Save(path, saved))
	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 42, *got.Player.Volume)
	assert.Equal(t, []Track{{Path: "/music/one.flac", Name: "One"}, {Path: "/music/two.flac", Name: "Two"}}, got.Player.Playlist)
	assert.Equal(t, Browser{Cwd: "/music"}, got.Browser)
	assert.True(t, got.Lyrics.FollowLine)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "focus =")
	assert.NotContains(t, string(data), "hidden =")
}
