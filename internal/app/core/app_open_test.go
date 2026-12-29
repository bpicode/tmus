package core

import (
	"testing"

	"github.com/bpicode/tmus/internal/app/player"
	"github.com/bpicode/tmus/internal/config"
	"github.com/stretchr/testify/assert"
)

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
