package ipc

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/bpicode/tmus/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSessionBackend struct {
	handle     requestHandler
	serveCount int
	closeCount int
	closeErr   error
}

func (b *fakeSessionBackend) Serve(handle requestHandler) error {
	b.handle = handle
	b.serveCount++
	return nil
}

func (b *fakeSessionBackend) Close() error {
	b.closeCount++
	return b.closeErr
}

func TestOpenOffReturnsNoopSession(t *testing.T) {
	session, err := Open(config.IPCConfig{SingleInstance: config.SingleInstanceOff}, nil)
	require.NoError(t, err)
	require.NotNil(t, session)
	assert.False(t, session.Handled())
	assert.NoError(t, session.Serve(nil))
	assert.NoError(t, session.Close())
	assert.NoError(t, session.Close())
}

func TestOpenRejectsInvalidMode(t *testing.T) {
	session, err := Open(config.IPCConfig{SingleInstance: "magic"}, nil)
	assert.Nil(t, session)
	assert.ErrorContains(t, err, `unsupported single-instance mode "magic"`)
}

func TestSessionLifecycle(t *testing.T) {
	closeErr := errors.New("close failed")
	backend := &fakeSessionBackend{closeErr: closeErr}
	session := &Session{backend: backend}
	openFiles := func([]string) error { return nil }

	require.NoError(t, session.Serve(openFiles))
	require.NotNil(t, backend.handle)
	assert.NoError(t, backend.handle(request{}))
	assert.Equal(t, 1, backend.serveCount)
	assert.ErrorIs(t, session.Serve(openFiles), errAlreadyServed)

	assert.ErrorIs(t, session.Close(), closeErr)
	assert.ErrorIs(t, session.Close(), closeErr)
	assert.Equal(t, 1, backend.closeCount)
	assert.ErrorIs(t, session.Serve(openFiles), errSessionClosed)
}

func TestHandledSessionCannotServe(t *testing.T) {
	session := &Session{handled: true}
	assert.True(t, session.Handled())
	assert.ErrorIs(t, session.Serve(nil), errAlreadyHanded)
}

func TestServeDeliversFileRequestsAndReportsErrors(t *testing.T) {
	backend := &fakeSessionBackend{}
	session := &Session{backend: backend}
	var opened []string
	handlerErr := errors.New("open failed")
	require.NoError(t, session.Serve(func(paths []string) error {
		opened = paths
		return handlerErr
	}))
	assert.NoError(t, backend.handle(request{}))
	assert.Empty(t, opened)

	paths := []string{"song.mp3", "radio.stream"}
	err := backend.handle(request{Paths: paths})
	assert.ErrorIs(t, err, handlerErr)
	assert.Equal(t, paths, opened)
}

func TestNewRequestPreservesSenderPathMeaning(t *testing.T) {
	senderDir := t.TempDir()
	t.Chdir(senderDir)

	req := newRequest([]string{"song.mp3", "https://example.com/radio.mp3", "arch://zip:album.zip::track.mp3"})
	t.Chdir(t.TempDir())

	assert.Equal(t, []string{
		filepath.Join(senderDir, "song.mp3"),
		"https://example.com/radio.mp3",
		"arch://zip:" + filepath.Join(senderDir, "album.zip") + "::track.mp3",
	}, req.Paths)
}
