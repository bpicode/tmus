package player

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStopCancelsPendingTrackOpen(t *testing.T) {
	opening := make(chan struct{})
	canceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(opening)
		<-r.Context().Done()
		close(canceled)
	}))
	t.Cleanup(server.Close)
	engine := NewEngine(Options{SampleRate: 44100})
	t.Cleanup(engine.CloseAndWait)
	playbackID := engine.Play(server.URL + "/pending.mp3")
	require.NotZero(t, playbackID)
	select {
	case <-opening:
	case <-time.After(time.Second):
		t.Fatal("playback request did not reach the server")
	}
	engine.Stop()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("stop did not cancel the pending request")
	}
	select {
	case event := <-engine.Events():
		assert.Equal(t, EventTrackError, event.Type)
		assert.Equal(t, playbackID, event.PlaybackID)
	case <-time.After(time.Second):
		t.Fatal("missing result from the pending request")
	}
}

func TestEngineCloseAndWaitFinishesCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := NewEngine(Options{SampleRate: 44100})
		streamer := &shutdownStreamer{entered: make(chan struct{}), release: make(chan struct{})}
		e.mu.Lock()
		e.streamer = streamer
		e.mu.Unlock()
		e.Close()
		<-streamer.entered

		finished := make(chan struct{})
		go func() {
			e.CloseAndWait()
			close(finished)
		}()
		synctest.Wait()
		select {
		case <-finished:
			t.Error("CloseAndWait returned before the stream was closed")
		default:
		}
		close(streamer.release)
		<-finished
		_, open := <-e.Events()
		assert.False(t, open, "engine events are closed when cleanup completes")
		assert.True(t, e.analyzer.closed.Load(), "the analyzer is stopped")
	})
}

func TestEngineCloseAndWaitConcurrentCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := NewEngine(Options{SampleRate: 44100})
		var wg sync.WaitGroup
		for range 3 {
			wg.Go(e.CloseAndWait)
		}
		wg.Wait()
		_, open := <-e.Events()
		assert.False(t, open)
	})
}

func TestEngineSeekReturnsOnShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		e := &Engine{ctx: ctx, cancel: cancel, cmdCh: make(chan command, 1)}
		result := make(chan SeekResult, 1)
		go func() { result <- e.SeekTo(0) }()
		<-e.cmdCh // Accept the seek without sending a reply.
		e.Close()
		assert.Equal(t, SeekResult{}, <-result)
	})
}

type shutdownStreamer struct {
	beep.StreamSeekCloser
	entered chan struct{}
	release chan struct{}
}

func (s *shutdownStreamer) Close() error {
	close(s.entered)
	<-s.release
	return nil
}
