package core

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bpicode/tmus/internal/app/library"
	"github.com/bpicode/tmus/internal/app/lyrics"
	"github.com/bpicode/tmus/internal/app/player"
	"github.com/bpicode/tmus/internal/config"
)

// PlaybackState describes the current playback mode.
type PlaybackState int

const (
	PlaybackStopped PlaybackState = iota
	PlaybackPlaying
	PlaybackPaused
)

// State is the shared application state for the UI.
type State struct {
	Playlist    []Track
	PlaylistErr error
	Playing     int
	Cursor      int
	QueueMode   QueueMode
	Playback    Playback
	Volume      int
}

// Elapsed returns the playback time elapsed for the current track.
func (s *State) Elapsed() time.Duration {
	return s.Playback.Elapsed()
}

// CommandType identifies a player command.
type CommandType int

const (
	CmdAdd CommandType = iota
	CmdAddAll
	CmdClear
	CmdSelectUp
	CmdSelectDown
	CmdSelectTop
	CmdSelectBottom
	CmdSelectPageUp
	CmdSelectPageDown
	CmdSelectIndex
	CmdPlayFromCursor
	CmdPlayIfStopped
	CmdNext
	CmdPrev
	CmdStop
	CmdTogglePause
	CmdPlayPause
	CmdRemoveAt
	CmdMoveUp
	CmdMoveDown
	CmdSetQueueMode
	CmdVolumeUp
	CmdVolumeDown
	CmdToggleMute
	CmdSetVolume
	CmdSeekBy
	CmdRequestMetadata
	CmdRequestLyrics
	cmdOpenTracks
)

// Command represents a player action to apply.
type Command struct {
	Type       CommandType
	Track      Track
	Tracks     []Track
	Index      int
	Mode       QueueMode
	Count      int
	Offset     time.Duration
	Volume     int
	TrackID    uint64
	Path       string
	Scope      MetadataScope
	openAction config.OpenAction
	done       chan struct{}
}

// StateChange identifies which parts of the app state changed.
type StateChange uint32

const (
	StateChangeNone     StateChange = 0
	StateChangePlaylist StateChange = 1 << iota
	StateChangeSelection
	StateChangePlaying
	StateChangePlayback
	StateChangeQueue
	StateChangeVolume
	StateChangeMetadata
	StateChangeError
)

// StateEventSource indicates the origin of a state change.
type StateEventSource int

const (
	StateEventCommand StateEventSource = iota
	StateEventPlayer
	StateEventMetadata
)

// StateEvent signals that the app state was updated after a command or event.
type StateEvent struct {
	Source  StateEventSource
	Command Command
	Changes StateChange
}

// App owns playback and playlist state.
type App struct {
	state   State
	stateMu sync.RWMutex

	engine *player.Engine
	queue  QueueStrategy
	lib    *library.Library

	lastVolume          int
	nextTrackID         uint64
	requestedPlaybackID uint64
	activePlaybackID    uint64
	pauseOnStart        bool

	cmdChan      chan Command
	commandWG    sync.WaitGroup
	playerEvents *topic[player.Event]
	stateEvents  *topic[StateEvent]
	ctx          context.Context
	cancel       context.CancelFunc
	shutdownWG   sync.WaitGroup
	forwardWG    sync.WaitGroup
	closed       atomic.Bool

	metadataChan   chan MetadataEvent
	metadataQueue  chan metadataRequest
	metadataCache  *metadataCache
	metadataWG     sync.WaitGroup
	metadataEvents *topic[MetadataEvent]

	lyricsChan     chan LyricsEvent
	lyricsQueue    chan lyricsRequest
	lyricsResolver *lyrics.Resolver
	lyricsCache    *lyricsCache
	lyricsWG       sync.WaitGroup
	lyricsEvents   *topic[LyricsEvent]
}

var (
	// ErrAppClosed is returned when dispatching to a closed app.
	ErrAppClosed = errors.New("app is closed")
	// ErrCommandQueueFull is returned when the command queue is full.
	ErrCommandQueueFull = errors.New("command queue full")
)

// DefaultVolume is the initial volume level (0-100).
const DefaultVolume = 100

const (
	metadataWorkerCount = 1
	lyricsWorkerCount   = 1
)

type metadataRequest struct {
	TrackID uint64
	Path    string
	Scope   MetadataScope
}

// New constructs a new App.
func New(cfg config.Config) *App {
	ctx, cancel := context.WithCancel(context.Background())
	lib := library.New(library.Options{
		MaxArchiveMemberBytes: int64(cfg.Library.MaxArchiveMemberSize),
	})
	app := &App{
		engine: player.NewEngine(player.Options{
			SampleRate:      cfg.Audio.SampleRate,
			ResampleQuality: cfg.Audio.ResampleQuality,
			BufferDuration:  time.Duration(cfg.Audio.BufferMs) * time.Millisecond,
			Library:         lib,
		}),
		lib: lib,
		state: State{
			Playing:   -1,
			Cursor:    -1,
			QueueMode: QueueModeLinear,
			Playback: Playback{
				State: PlaybackStopped,
			},
			Volume: DefaultVolume,
		},
		queue:          LinearStrategy{},
		lastVolume:     DefaultVolume,
		metadataChan:   make(chan MetadataEvent, 32),
		metadataQueue:  make(chan metadataRequest, 2048),
		lyricsChan:     make(chan LyricsEvent, 32),
		lyricsQueue:    make(chan lyricsRequest, 2048),
		metadataCache:  newMetadataCache(),
		lyricsCache:    newLyricsCache(),
		cmdChan:        make(chan Command, 256),
		ctx:            ctx,
		cancel:         cancel,
		playerEvents:   newTopic[player.Event](),
		metadataEvents: newTopic[MetadataEvent](),
		lyricsEvents:   newTopic[LyricsEvent](),
		stateEvents:    newTopic[StateEvent](),
	}
	app.lyricsResolver = lyrics.NewResolver(
		lyrics.NewSidecarProvider(lib),
		lyrics.NewEmbeddedProvider(app.readLyricsFromTagsCached),
		lyrics.NewLrcLibProvider(cfg.Lyrics.LrcLib, cfg.Cache.Dir),
	)
	app.commandWG.Go(app.commandLoop)
	app.forwardWG.Go(app.forwardPlayerEvents)
	app.forwardWG.Go(app.forwardMetadataEvents)
	app.forwardWG.Go(app.forwardLyricsEvents)
	for range metadataWorkerCount {
		app.metadataWG.Go(app.metadataWorker)
	}
	for range lyricsWorkerCount {
		app.lyricsWG.Go(app.lyricsWorker)
	}
	app.engine.SetVolume(DefaultVolume)

	app.shutdownWG.Go(func() {
		<-app.ctx.Done()
		app.commandWG.Wait()
		app.metadataWG.Wait()
		app.lyricsWG.Wait()
		close(app.metadataChan)
		close(app.lyricsChan)
		app.engine.CloseAndWait()
		app.forwardWG.Wait()
	})

	return app
}

// Restore loads playlist and queue state without starting playback.
func (a *App) Restore(tracks []Track, cursor int, mode QueueMode) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	a.nextTrackID = 0
	a.state.Playlist = make([]Track, 0, len(tracks))
	for _, track := range tracks {
		if track.ID == 0 {
			track.ID = a.nextID()
		} else if track.ID > a.nextTrackID {
			a.nextTrackID = track.ID
		}
		a.state.Playlist = append(a.state.Playlist, track)
	}
	a.state.PlaylistErr = nil
	a.state.Playing = -1
	if cursor >= 0 && cursor < len(tracks) {
		a.state.Cursor = cursor
	} else if len(tracks) > 0 {
		a.state.Cursor = 0
	} else {
		a.state.Cursor = -1
	}
	a.resetPlaybackState()
	a.setQueueMode(mode)
}

// State returns a snapshot of the current state.
func (a *App) State() State {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return copyState(a.state)
}

// IsPlaying reports whether playback is active without copying the playlist.
func (a *App) IsPlaying() bool {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.state.Playback.State == PlaybackPlaying
}

// Library returns the configured library service used by the app.
func (a *App) Library() *library.Library {
	return a.lib
}

// Dispatch queues a command for processing.
func (a *App) Dispatch(cmd Command) error {
	if a.closed.Load() {
		return ErrAppClosed
	}
	select {
	case <-a.ctx.Done():
		return ErrAppClosed
	case a.cmdChan <- cmd:
		return nil
	default:
		return ErrCommandQueueFull
	}
}

// SubscribePlayerEvents registers a new player event subscriber.
// Use the returned unsubscribe func to stop receiving events.
func (a *App) SubscribePlayerEvents() (<-chan player.Event, func()) {
	return a.playerEvents.subscribe()
}

// SubscribeMetadataEvents registers a new metadata event subscriber.
// Use the returned unsubscribe func to stop receiving events.
func (a *App) SubscribeMetadataEvents() (<-chan MetadataEvent, func()) {
	return a.metadataEvents.subscribe()
}

// SubscribeLyricsEvents registers a new lyrics event subscriber.
// Use the returned unsubscribe func to stop receiving events.
func (a *App) SubscribeLyricsEvents() (<-chan LyricsEvent, func()) {
	return a.lyricsEvents.subscribe()
}

// SubscribeStateEvents registers a new state event subscriber.
// Use the returned unsubscribe func to stop receiving events.
func (a *App) SubscribeStateEvents() (<-chan StateEvent, func()) {
	return a.stateEvents.subscribe()
}

// apply executes a command and returns its state changes and newly added tracks.
func (a *App) apply(cmd Command) (StateChange, []Track) {
	if cmd.Type == CmdRequestMetadata {
		a.requestMetadata(cmd.TrackID, cmd.Path, cmd.Scope)
		return StateChangeNone, nil
	}

	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	before := copyState(a.state)
	var added []Track
	switch cmd.Type {
	case CmdAdd:
		added = a.addTracks(cmd.Track)
	case CmdAddAll:
		added = a.addTracks(cmd.Tracks...)
	case cmdOpenTracks:
		added = a.openTracks(cmd.Tracks, cmd.openAction)
	case CmdClear:
		a.clearPlaylist()
		a.stopPlayback()
	case CmdSelectUp:
		a.selectRelative(-1)
	case CmdSelectDown:
		a.selectRelative(1)
	case CmdSelectTop:
		a.selectIndex(0)
	case CmdSelectBottom:
		a.selectIndex(len(a.state.Playlist) - 1)
	case CmdSelectPageUp:
		a.selectRelative(-max(cmd.Count, 1))
	case CmdSelectPageDown:
		a.selectRelative(max(cmd.Count, 1))
	case CmdSelectIndex:
		a.selectIndex(cmd.Index)
	case CmdPlayIfStopped:
		if a.requestedPlaybackID != 0 || a.state.Playback.State != PlaybackStopped {
			break
		}
		fallthrough
	case CmdPlayFromCursor:
		index := a.playFromCursor()
		if index >= 0 {
			a.playIndex(index)
		}
	case CmdNext:
		index := a.next()
		if index >= 0 {
			a.playIndex(index)
		} else {
			a.stop()
			a.stopPlayback()
		}
	case CmdPrev:
		index := a.prev()
		if index >= 0 {
			a.playIndex(index)
		}
	case CmdStop:
		a.stop()
		a.stopPlayback()
	case CmdTogglePause, CmdPlayPause:
		switch {
		case a.state.Playback.State != PlaybackStopped:
			a.engine.TogglePause()
		case a.requestedPlaybackID != 0:
			// The engine cannot drain commands while it opens the source.
			a.pauseOnStart = !a.pauseOnStart
		case cmd.Type == CmdPlayPause:
			a.playIndex(a.playFromCursor())
		}
	case CmdRemoveAt:
		removedPlaying, removed := a.removeAt(cmd.Index)
		if removed && removedPlaying {
			a.stopPlayback()
		}
	case CmdMoveUp:
		a.moveUp()
	case CmdMoveDown:
		a.moveDown()
	case CmdSetQueueMode:
		a.setQueueMode(cmd.Mode)
	case CmdVolumeUp:
		a.adjustVolume(VolumeStep)
	case CmdVolumeDown:
		a.adjustVolume(-VolumeStep)
	case CmdToggleMute:
		a.toggleMute()
	case CmdSetVolume:
		a.setVolume(cmd.Volume)
	case CmdSeekBy:
		a.seekBy(cmd.Offset)
	case CmdRequestLyrics:
		a.requestLyrics(cmd.TrackID, cmd.Path)
	}
	return DiffState(before, a.state), added
}

func (a *App) commandLoop() {
	for {
		select {
		case <-a.ctx.Done():
			a.closeStateSubscribers()
			return
		case cmd := <-a.cmdChan:
			changes, added := a.apply(cmd)
			if changes != StateChangeNone {
				a.stateEvents.broadcast(StateEvent{
					Source:  StateEventCommand,
					Command: cmd,
					Changes: changes,
				})
			}
			if cmd.done != nil {
				close(cmd.done)
			}
			// A full metadata queue needs the state lock free to drain results.
			for _, track := range added {
				a.enqueueMetadataRead(track)
			}
		}
	}
}

// HandlePlayerEvent updates state in response to a player event.
func (a *App) HandlePlayerEvent(event player.Event) {
	a.handlePlayerEvent(event, false)
}

func (a *App) handlePlayerEvent(event player.Event, fromEngine bool) {
	a.stateMu.Lock()
	if fromEngine && event.PlaybackID != a.requestedPlaybackID {
		a.stateMu.Unlock()
		return
	}
	before := copyState(a.state)
	switch event.Type {
	case player.EventTrackEnded:
		a.activePlaybackID = 0
		a.state.Playback.NowPlaying = NowPlaying{}
		index := a.next()
		if index >= 0 {
			a.playIndex(index)
		} else {
			a.resetPlaybackState()
		}
	case player.EventTrackError:
		a.activePlaybackID = 0
		a.state.Playback.NowPlaying = NowPlaying{}
		a.state.PlaylistErr = event.Err
		index := a.next()
		if index >= 0 {
			a.playIndex(index)
		} else {
			a.resetPlaybackState()
		}
	case player.EventTrackStarted:
		a.state.PlaylistErr = nil
		a.state.Playback = Playback{
			State:     PlaybackPlaying,
			Source:    event.Path,
			StartedAt: time.Now(),
			Duration:  event.Dur,
		}
		a.activePlaybackID = event.PlaybackID
		if a.pauseOnStart {
			a.pauseOnStart = false
			a.engine.TogglePause()
		}
	case player.EventSourceMetadata:
		if a.state.Playback.State != PlaybackStopped &&
			a.state.Playback.Source == event.Path &&
			a.activePlaybackID == event.PlaybackID {
			a.state.Playback.NowPlaying = NowPlaying{
				DisplayTitle: event.Metadata.DisplayTitle,
				Artist:       event.Metadata.Artist,
				Title:        event.Metadata.Title,
				Album:        event.Metadata.Album,
				SourceName:   event.Metadata.SourceName,
			}
		}
	case player.EventTrackPaused:
		if a.state.Playback.State == PlaybackPlaying {
			a.state.Playback.State = PlaybackPaused
			a.state.Playback.PausedAt = time.Now()
		}
	case player.EventTrackResumed:
		if a.state.Playback.State == PlaybackPaused {
			a.state.Playback.State = PlaybackPlaying
			if !a.state.Playback.PausedAt.IsZero() {
				a.state.Playback.PausedFor += time.Since(a.state.Playback.PausedAt)
				a.state.Playback.PausedAt = time.Time{}
			}
		}
	case player.EventTrackStopped:
		a.resetPlaybackState()
	}
	after := copyState(a.state)
	a.stateMu.Unlock()
	changes := DiffState(before, after)
	if changes != StateChangeNone {
		a.stateEvents.broadcast(StateEvent{
			Source:  StateEventPlayer,
			Changes: changes,
		})
	}
}

// Shutdown shuts down the player engine and background workers.
func (a *App) Shutdown() {
	if a.closed.Swap(true) {
		return
	}
	a.cancel()
	a.engine.Close()
}

// ShutdownAndWait shuts down the engine and waits for all application-owned
// background work, including event forwarding, to finish.
func (a *App) ShutdownAndWait() {
	a.Shutdown()
	a.shutdownWG.Wait()
}

func (a *App) forwardPlayerEvents() {
	for event := range a.engine.Events() {
		a.handlePlayerEvent(event, true)
		a.playerEvents.broadcast(event)
	}
	a.playerEvents.close()
}

func (a *App) forwardMetadataEvents() {
	for event := range a.metadataChan {
		a.updatePlayList(event)
		a.metadataEvents.broadcast(event)
	}
	a.metadataEvents.close()
}

func (a *App) forwardLyricsEvents() {
	for event := range a.lyricsChan {
		a.lyricsEvents.broadcast(event)
	}
	a.lyricsEvents.close()
}

func copyState(s State) State {
	if len(s.Playlist) == 0 {
		return s
	}
	s.Playlist = slices.Clone(s.Playlist)
	return s
}

func (a *App) resetPlaybackState() {
	a.state.Playback = Playback{State: PlaybackStopped}
	a.requestedPlaybackID = 0
	a.activePlaybackID = 0
	a.pauseOnStart = false
}

func (a *App) stopPlayback() {
	a.resetPlaybackState()
	a.engine.Stop()
}

func (a *App) seekBy(offset time.Duration) {
	if a.state.Playback.State == PlaybackStopped {
		return
	}

	elapsed := a.state.Elapsed()
	target := max(elapsed+offset, 0)

	if a.state.Playback.Duration > 0 && target >= a.state.Playback.Duration {
		index := a.next()
		if index >= 0 {
			a.playIndex(index)
		} else {
			a.stop()
			a.stopPlayback()
		}
		return
	}

	result := a.engine.SeekTo(target)
	if !result.Ok {
		return
	}
	pos := target
	if result.Pos > 0 {
		pos = result.Pos
	}
	if result.Dur > 0 {
		a.state.Playback.Duration = result.Dur
	}

	if a.state.Playback.State == PlaybackPaused && !a.state.Playback.PausedAt.IsZero() {
		a.state.Playback.StartedAt = a.state.Playback.PausedAt.Add(-a.state.Playback.PausedFor - pos)
		return
	}
	a.state.Playback.StartedAt = time.Now().Add(-a.state.Playback.PausedFor - pos)
}

func (a *App) playIndex(index int) {
	if index < 0 || index >= len(a.state.Playlist) {
		return
	}
	a.resetPlaybackState()
	a.requestedPlaybackID = a.engine.Play(a.state.Playlist[index].Path)
}

func (a *App) setQueueMode(mode QueueMode) {
	if mode == a.state.QueueMode {
		return
	}
	switch mode {
	case QueueModeShuffle:
		a.queue = NewShuffleStrategy()
		a.state.QueueMode = mode
	case QueueModeRepeatOne:
		a.queue = RepeatOneStrategy{}
		a.state.QueueMode = mode
	case QueueModeRepeatAll:
		a.queue = RepeatAllStrategy{}
		a.state.QueueMode = mode
	case QueueModeStopAfterCurrent:
		a.queue = StopAfterCurrentStrategy{}
		a.state.QueueMode = mode
	default:
		a.queue = LinearStrategy{}
		a.state.QueueMode = QueueModeLinear
	}
}

func (a *App) closeStateSubscribers() {
	a.stateEvents.close()
}
