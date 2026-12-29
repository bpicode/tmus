package core

import (
	"github.com/bpicode/tmus/internal/app/library"
	"github.com/bpicode/tmus/internal/config"
)

// OpenFiles resolves the paths and applies one playlist operation for the
// accepted tracks. Unsupported paths are skipped and an empty batch is a no-op.
func (a *App) OpenFiles(paths []string, action config.OpenAction) error {
	if err := action.Validate(); err != nil {
		return err
	}
	tracks := make([]Track, 0, len(paths))
	for _, path := range paths {
		if entry, err := a.lib.EntryFromPath(library.AbsolutePath(path)); err == nil && entry.IsAudio() {
			tracks = append(tracks, Track{Name: entry.Name(), Path: entry.Path()})
		}
	}
	if len(tracks) == 0 {
		return nil
	}
	done := make(chan struct{})
	if err := a.Dispatch(Command{Type: cmdOpenTracks, Tracks: tracks, openAction: action, done: done}); err != nil {
		return err
	}
	select {
	case <-done:
		return nil
	case <-a.ctx.Done():
		// The command loop may finish applying this batch during shutdown.
		a.commandWG.Wait()
		select {
		case <-done:
			return nil
		default:
			return ErrAppClosed
		}
	}
}

func (a *App) openTracks(tracks []Track, action config.OpenAction) []Track {
	switch action {
	case config.OpenReplace, config.OpenReplaceAndPlay:
		a.clearPlaylist()
	}
	first := len(a.state.Playlist)
	added := a.addTracks(tracks...)

	switch action {
	case config.OpenReplace:
		a.stopPlayback()
	case config.OpenAppendAndPlayIfStopped:
		if a.requestedPlaybackID != 0 || a.state.Playback.State != PlaybackStopped {
			return added
		}
		fallthrough
	case config.OpenAppendAndPlay, config.OpenReplaceAndPlay:
		a.selectIndex(first)
		a.playIndex(a.playFromCursor())
	}
	return added
}
