package core

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bpicode/tmus/internal/app/player"
	"github.com/bpicode/tmus/internal/config"
	"github.com/stretchr/testify/require"
)

func TestStopCanCancelOpeningTrackAfterPauseBurst(t *testing.T) {
	opening := make(chan struct{})
	canceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
			return
		}
		close(opening)
		<-r.Context().Done()
		close(canceled)
	}))
	t.Cleanup(server.Close)

	app := New(config.Default())
	t.Cleanup(app.ShutdownAndWait)
	app.Restore([]Track{{Path: server.URL + "/stall.mp3"}}, 0, QueueModeLinear)
	require.NoError(t, app.Dispatch(Command{Type: CmdPlayFromCursor}))
	select {
	case <-opening:
	case <-time.After(5 * time.Second):
		t.Fatal("track did not start opening")
	}
	for range 16 {
		require.NoError(t, app.Dispatch(Command{Type: CmdTogglePause}))
	}
	require.NoError(t, app.Dispatch(Command{Type: CmdStop}))
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("pause commands prevented Stop from canceling the opening track")
	}
	require.Equal(t, -1, app.State().Playing)
}

func TestTogglePauseWhileTrackIsOpening(t *testing.T) {
	app := New(config.Default())
	t.Cleanup(app.ShutdownAndWait)
	app.stateMu.Lock()
	app.requestedPlaybackID = 1
	app.stateMu.Unlock()

	app.apply(Command{Type: CmdPlayPause})
	require.True(t, app.pauseOnStart)
	app.apply(Command{Type: CmdTogglePause})
	require.False(t, app.pauseOnStart)

	app.apply(Command{Type: CmdTogglePause})
	app.handlePlayerEvent(player.Event{Type: player.EventTrackStarted, PlaybackID: 1}, true)
	require.False(t, app.pauseOnStart)
}
