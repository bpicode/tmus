package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bpicode/tmus/internal/app/library"
	"github.com/bpicode/tmus/internal/app/player"
	"github.com/bpicode/tmus/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenTracks(t *testing.T) {
	const initialID = 99
	tests := []struct {
		name       string
		action     config.OpenAction
		playback   PlaybackState
		pending    bool
		wantPaths  []string
		wantCursor int
		wantPlay   bool
		wantStop   bool
	}{
		{"append", config.OpenAppend, PlaybackPlaying, false, []string{"old.mp3", "first.mp3", "second.mp3"}, 0, false, false},
		{"append and play", config.OpenAppendAndPlay, PlaybackPaused, false, []string{"old.mp3", "first.mp3", "second.mp3"}, 1, true, false},
		{"play if stopped", config.OpenAppendAndPlayIfStopped, PlaybackStopped, false, []string{"old.mp3", "first.mp3", "second.mp3"}, 1, true, false},
		{"append if playing", config.OpenAppendAndPlayIfStopped, PlaybackPlaying, false, []string{"old.mp3", "first.mp3", "second.mp3"}, 0, false, false},
		{"append if paused", config.OpenAppendAndPlayIfStopped, PlaybackPaused, false, []string{"old.mp3", "first.mp3", "second.mp3"}, 0, false, false},
		{"append if starting", config.OpenAppendAndPlayIfStopped, PlaybackStopped, true, []string{"old.mp3", "first.mp3", "second.mp3"}, 0, false, false},
		{"replace while starting", config.OpenReplace, PlaybackStopped, true, []string{"first.mp3", "second.mp3"}, 0, false, true},
		{"replace and play", config.OpenReplaceAndPlay, PlaybackPlaying, false, []string{"first.mp3", "second.mp3"}, 0, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := New(config.Default())
			t.Cleanup(app.ShutdownAndWait)
			app.Restore([]Track{{Path: "old.mp3"}}, 0, QueueModeRepeatAll)
			app.SetVolume(37)

			app.stateMu.Lock()
			defer app.stateMu.Unlock()
			app.state.Playback.State = tt.playback
			if tt.pending || tt.playback != PlaybackStopped {
				app.requestedPlaybackID = initialID
				app.state.Playing = 0
			}
			app.openTracks([]Track{{Path: "first.mp3"}, {Path: "second.mp3"}}, tt.action)

			paths := make([]string, 0, len(app.state.Playlist))
			for _, track := range app.state.Playlist {
				paths = append(paths, track.Path)
			}
			assert.Equal(t, tt.wantPaths, paths)
			assert.Equal(t, tt.wantCursor, app.state.Cursor)
			assert.Equal(t, QueueModeRepeatAll, app.state.QueueMode)
			assert.Equal(t, 37, app.state.Volume)
			switch {
			case tt.wantPlay:
				assert.NotZero(t, app.requestedPlaybackID)
				assert.NotEqual(t, uint64(initialID), app.requestedPlaybackID)
				assert.Equal(t, tt.wantCursor, app.state.Playing)
			case tt.wantStop:
				assert.Zero(t, app.requestedPlaybackID)
				assert.Equal(t, -1, app.state.Playing)
			default:
				assert.Equal(t, uint64(initialID), app.requestedPlaybackID)
				assert.Equal(t, tt.playback, app.state.Playback.State)
			}
		})
	}
}

func TestOpenFilesReplacesWithRecognizedPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	app := New(config.Default())
	t.Cleanup(app.ShutdownAndWait)
	app.Restore([]Track{{Path: "old.mp3"}}, 0, QueueModeLinear)

	unsupported := []string{"", "notes.txt"}
	require.NoError(t, app.OpenFiles(unsupported, config.OpenReplace))
	require.Len(t, app.State().Playlist, 1)
	assert.Equal(t, "old.mp3", app.State().Playlist[0].Path)

	const remote = "https://example.com/radio"
	const archive = "arch://zip:songs.zip::track.mp3"
	paths := []string{"missing.mp3", "notes.txt", remote, archive, "station.stream"}
	require.NoError(t, app.OpenFiles(paths, config.OpenReplace))
	playlist := app.State().Playlist
	require.Len(t, playlist, 4)
	assert.Equal(t, filepath.Join(dir, "missing.mp3"), playlist[0].Path)
	assert.Equal(t, remote, playlist[1].Path)
	assert.Equal(t, "arch://zip:"+filepath.Join(dir, "songs.zip")+"::track.mp3", playlist[2].Path)
	assert.Equal(t, filepath.Join(dir, "station.stream"), playlist[3].Path)
}

func TestOpenFilesWithMoreTracksThanMetadataQueue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "song.mp3")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	app := New(config.Default())
	t.Cleanup(app.ShutdownAndWait)
	app.putCachedMetadata(path, MetadataBasic, library.Metadata{Title: "Tagged track"})

	paths := make([]string, 2*cap(app.metadataQueue))
	for i := range paths {
		paths[i] = path
	}
	done := make(chan error, 1)
	go func() { done <- app.OpenFiles(paths, config.OpenAppend) }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("opening files blocked on the metadata queues")
	}
	state := app.State()
	require.Len(t, state.Playlist, len(paths))
	require.Eventually(t, func() bool {
		state := app.State()
		return state.Playlist[len(paths)-1].Title == "Tagged track"
	}, 5*time.Second, 10*time.Millisecond)
}

func TestSupersededPlaybackEventsLeaveNewRequestAlone(t *testing.T) {
	app := New(config.Default())
	t.Cleanup(app.ShutdownAndWait)
	app.Restore([]Track{{Path: "same.mp3"}, {Path: "same.mp3"}}, 1, QueueModeLinear)
	app.stateMu.Lock()
	app.requestedPlaybackID = 2
	app.state.Playing = 1
	app.stateMu.Unlock()
	for _, eventType := range []player.EventType{player.EventTrackStopped, player.EventTrackError, player.EventTrackStarted, player.EventTrackEnded} {
		app.handlePlayerEvent(player.Event{Type: eventType, Path: "same.mp3", PlaybackID: 1}, true)
		assert.Equal(t, 1, app.State().Playing)
		assert.Equal(t, PlaybackStopped, app.State().Playback.State)
		assert.Equal(t, uint64(2), app.requestedPlaybackID)
	}
	app.handlePlayerEvent(player.Event{Type: player.EventTrackStarted, Path: "same.mp3", PlaybackID: 2}, true)
	assert.Equal(t, PlaybackPlaying, app.State().Playback.State)
}
