package session

import "github.com/bpicode/tmus/internal/app/core"

// Restore applies the saved player state without starting playback.
func (p Player) Restore(app *core.App) {
	tracks := make([]core.Track, 0, len(p.Playlist))
	cursor, playing := -1, -1
	for i, entry := range p.Playlist {
		if entry.Path == "" {
			continue
		}
		if i == p.Cursor {
			cursor = len(tracks)
		}
		if i == p.Playing {
			playing = len(tracks)
		}
		name := entry.Name
		if name == "" {
			if libraryEntry, err := app.Library().EntryFromPath(entry.Path); err == nil {
				name = libraryEntry.Name()
			}
		}
		tracks = append(tracks, core.Track{
			Path: entry.Path, Name: name, Artist: entry.Artist, Title: entry.Title,
			Album: entry.Album, Duration: entry.Duration,
		})
	}
	if cursor < 0 {
		cursor = playing
	}
	app.Restore(tracks, cursor, ParseQueueMode(p.QueueMode))
	volume := core.DefaultVolume
	if p.Volume != nil {
		volume = *p.Volume
	}
	app.SetVolume(volume)
}

// PlayerFromState captures the fields persisted in the session file.
func PlayerFromState(state core.State) Player {
	tracks := make([]Track, 0, len(state.Playlist))
	for _, track := range state.Playlist {
		tracks = append(tracks, Track{
			Path: track.Path, Name: track.Name, Artist: track.Artist, Title: track.Title,
			Album: track.Album, Duration: track.Duration,
		})
	}
	return Player{
		Volume: new(state.Volume), QueueMode: QueueModeString(state.QueueMode),
		Playlist: tracks, Playing: state.Playing, Cursor: state.Cursor,
	}
}
