package mpris

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bpicode/tmus/internal/app/core"
	"github.com/bpicode/tmus/internal/config"
	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/require"
)

func TestPlayKeepsPendingTrack(t *testing.T) {
	checkPlayKeepsPendingTrack(t, (*Service).Play)
}

func TestPlayPauseKeepsPendingTrack(t *testing.T) {
	checkPlayKeepsPendingTrack(t, (*Service).PlayPause)
}

func checkPlayKeepsPendingTrack(t *testing.T, command func(*Service) *dbus.Error) {
	t.Helper()
	opening := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/first.mp3" {
			close(opening)
		}
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)

	app := core.New(config.Default())
	t.Cleanup(app.ShutdownAndWait)
	app.Restore([]core.Track{
		{Path: server.URL + "/first.mp3"},
		{Path: server.URL + "/second.mp3"},
	}, 0, core.QueueModeLinear)
	service := &Service{app: app}
	require.Nil(t, service.PlayPause())
	select {
	case <-opening:
	case <-time.After(5 * time.Second):
		t.Fatal("first track did not start opening")
	}
	require.NoError(t, app.Dispatch(core.Command{Type: core.CmdSelectIndex, Index: 1}))
	require.Nil(t, command(service))
	require.NoError(t, app.Dispatch(core.Command{Type: core.CmdSetVolume, Volume: 37}))
	require.Eventually(t, func() bool {
		return app.State().Volume == 37
	}, 5*time.Second, time.Millisecond)
	state := app.State()
	require.Equal(t, 1, state.Cursor)
	require.Equal(t, 0, state.Playing, "the media command superseded the track that was still opening")
}
