package core

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPlaylistSelection(t *testing.T) {
	tests := []struct {
		name   string
		size   int
		cursor int
		cmd    Command
		want   int
	}{
		{"empty", 0, -1, Command{Type: CmdSelectDown}, -1},
		{"empty top", 0, -1, Command{Type: CmdSelectTop}, -1},
		{"unset cursor", 5, -1, Command{Type: CmdSelectPageDown, Count: 3}, 0},
		{"up", 5, 2, Command{Type: CmdSelectUp}, 1},
		{"down", 5, 2, Command{Type: CmdSelectDown}, 3},
		{"top", 5, 2, Command{Type: CmdSelectTop}, 0},
		{"bottom", 5, 2, Command{Type: CmdSelectBottom}, 4},
		{"page up", 5, 3, Command{Type: CmdSelectPageUp, Count: 2}, 1},
		{"page down", 5, 1, Command{Type: CmdSelectPageDown, Count: 2}, 3},
		{"past start", 5, 1, Command{Type: CmdSelectPageUp, Count: 3}, 0},
		{"past end", 5, 3, Command{Type: CmdSelectPageDown, Count: 3}, 4},
		{"zero count", 5, 2, Command{Type: CmdSelectPageUp}, 1},
		{"negative count", 5, 2, Command{Type: CmdSelectPageDown, Count: -2}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &App{state: State{Playlist: make([]Track, tt.size), Cursor: tt.cursor}}
			a.apply(tt.cmd)
			assert.Equal(t, tt.want, a.state.Cursor)
		})
	}
}

func TestRemoveAtClearsUnusedTrack(t *testing.T) {
	tracks := []Track{
		{ID: 1, Path: "/music/one.flac", Title: "One"},
		{ID: 2, Path: "/music/two.flac", Title: "Two"},
		{ID: 3, Path: "/music/three.flac", Title: "Three"},
	}
	tests := []struct {
		name           string
		index          int
		want           []Track
		wantPlaying    int
		wantCursor     int
		removedPlaying bool
	}{
		{"first", 0, tracks[1:], 0, 1, false},
		{"playing", 1, []Track{tracks[0], tracks[2]}, -1, 1, true},
		{"last", 2, tracks[:2], 1, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			playlist := slices.Clone(tracks)
			a := &App{
				state: State{Playlist: playlist, Playing: 1, Cursor: 2},
				queue: LinearStrategy{},
			}

			removedPlaying, removed := a.removeAt(tt.index)

			assert.True(t, removed)
			assert.Equal(t, tt.removedPlaying, removedPlaying)
			assert.Equal(t, tt.want, a.state.Playlist)
			assert.Equal(t, tt.wantPlaying, a.state.Playing)
			assert.Equal(t, tt.wantCursor, a.state.Cursor)
			// The original slice still exposes the vacated backing-array slot.
			assert.Zero(t, playlist[len(playlist)-1], "unused slot retains track data")
		})
	}
}
