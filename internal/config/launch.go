package config

import "fmt"

// LaunchConfig controls how files passed to tmus are opened.
type LaunchConfig struct {
	FilesOnStartup OpenAction `toml:"files_on_startup" comment:"Action for files passed to a new player."`
	FilesOnHandoff OpenAction `toml:"files_on_handoff" comment:"Action this player uses for file handoffs. Actions: append, append-and-play, append-and-play-if-stopped, replace, replace-and-play."`
}

// Validate checks both file actions.
func (c LaunchConfig) Validate() error {
	if err := c.FilesOnStartup.Validate(); err != nil {
		return fmt.Errorf("launch.files_on_startup: %w", err)
	}
	if err := c.FilesOnHandoff.Validate(); err != nil {
		return fmt.Errorf("launch.files_on_handoff: %w", err)
	}
	return nil
}

// OpenAction controls how a batch of files affects the playlist and playback.
type OpenAction string

const (
	// OpenAppend adds files to the end of the playlist.
	OpenAppend OpenAction = "append"
	// OpenAppendAndPlay appends files and starts the first new track.
	OpenAppendAndPlay OpenAction = "append-and-play"
	// OpenAppendAndPlayIfStopped starts the first new track only if stopped.
	OpenAppendAndPlayIfStopped OpenAction = "append-and-play-if-stopped"
	// OpenReplace replaces the playlist and stops playback.
	OpenReplace OpenAction = "replace"
	// OpenReplaceAndPlay replaces the playlist and starts the first new track.
	OpenReplaceAndPlay OpenAction = "replace-and-play"
)

// Validate reports whether the action is supported.
func (a OpenAction) Validate() error {
	switch a {
	case OpenAppend, OpenAppendAndPlay, OpenAppendAndPlayIfStopped, OpenReplace, OpenReplaceAndPlay:
		return nil
	default:
		return fmt.Errorf("unknown file action %q (use %s, %s, %s, %s, or %s)", a,
			OpenAppend, OpenAppendAndPlay, OpenAppendAndPlayIfStopped, OpenReplace, OpenReplaceAndPlay)
	}
}
