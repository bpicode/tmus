package player

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bpicode/tmus/internal/app/library"
	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/effects"
	"github.com/gopxl/beep/v2/speaker"
)

type EventType string

const (
	EventTrackStarted   EventType = "track_started"
	EventTrackEnded     EventType = "track_ended"
	EventTrackError     EventType = "track_error"
	EventTrackPaused    EventType = "track_paused"
	EventTrackResumed   EventType = "track_resumed"
	EventTrackStopped   EventType = "track_stopped"
	EventSourceMetadata EventType = "source_metadata"
)

type Event struct {
	Type       EventType
	Path       string
	Err        error
	Dur        time.Duration
	PlaybackID uint64
	Metadata   library.SourceMetadata
}

type commandType string

const (
	cmdPlay        commandType = "play"
	cmdStop        commandType = "stop"
	cmdTogglePause commandType = "toggle_pause"
	cmdSeek        commandType = "seek"
	cmdQuit        commandType = "quit"
)

type command struct {
	kind       commandType
	path       string
	playbackID uint64
	pos        time.Duration
	resp       chan SeekResult
}

// Options configures the audio engine.
type Options struct {
	SampleRate      int
	ResampleQuality int
	BufferDuration  time.Duration
	// Library resolves playback paths. If nil, default library options are used.
	Library *library.Library
}

// Engine runs audio playback in a background goroutine.
type Engine struct {
	cmdCh      chan command
	eventCh    chan Event
	loopWG     sync.WaitGroup
	metadataWG sync.WaitGroup

	mu          sync.Mutex
	streamer    beep.StreamSeekCloser
	ctrl        *beep.Ctrl
	volume      *effects.Volume
	sampleRate  beep.SampleRate
	targetRate  beep.SampleRate
	resampleQ   int
	bufferDur   time.Duration
	closed      atomic.Bool
	playID      atomic.Uint64
	paused      bool
	current     string
	currentID   uint64
	volumeLevel int
	sourceRate  beep.SampleRate
	trackDur    time.Duration
	lib         *library.Library
	analyzer    *spectrumAnalyzer

	ctx        context.Context
	cancel     context.CancelFunc
	playCancel context.CancelFunc
}

func NewEngine(opts Options) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	lib := opts.Library
	if lib == nil {
		lib = library.New(library.DefaultOptions())
	}
	e := &Engine{
		cmdCh:      make(chan command, 8),
		eventCh:    make(chan Event, 8),
		targetRate: beep.SampleRate(opts.SampleRate),
		resampleQ:  opts.ResampleQuality,
		bufferDur:  opts.BufferDuration,
		lib:        lib,
		ctx:        ctx,
		cancel:     cancel,
	}
	e.analyzer = newSpectrumAnalyzer(e.targetRate)
	e.loopWG.Go(e.loop)
	return e
}

func (e *Engine) Events() <-chan Event {
	return e.eventCh
}

// Spectrum returns the most recently completed spectrum analysis.
func (e *Engine) Spectrum() SpectrumSnapshot {
	return e.analyzer.latestSnapshot()
}

// Play requests playback and returns the ID used by events for this request.
func (e *Engine) Play(path string) uint64 {
	if e.closed.Load() {
		return 0
	}
	id := e.invalidatePlayback()
	if !e.sendCommand(command{kind: cmdPlay, path: path, playbackID: id}) {
		return 0
	}
	return id
}

func (e *Engine) Stop() {
	if e.closed.Load() {
		return
	}
	id := e.invalidatePlayback()
	e.sendCommand(command{kind: cmdStop, playbackID: id})
}

func (e *Engine) TogglePause() {
	if e.closed.Load() {
		return
	}
	e.sendCommand(command{kind: cmdTogglePause})
}

func (e *Engine) SeekTo(pos time.Duration) SeekResult {
	if e.closed.Load() {
		return SeekResult{}
	}
	resp := make(chan SeekResult, 1)
	if !e.sendCommand(command{kind: cmdSeek, pos: pos, resp: resp}) {
		return SeekResult{}
	}
	select {
	case result := <-resp:
		return result
	case <-e.ctx.Done():
		return SeekResult{}
	}
}

func (e *Engine) sendCommand(cmd command) bool {
	select {
	case e.cmdCh <- cmd:
		return true
	case <-e.ctx.Done():
		return false
	}
}

// Close requests shutdown and cancels in-flight playback work.
func (e *Engine) Close() {
	if e.closed.Swap(true) {
		return
	}
	e.cancel()
	e.cmdCh <- command{kind: cmdQuit}
}

// CloseAndWait requests shutdown and waits for playback resources, analysis,
// source metadata forwarding, and the engine loop to finish.
func (e *Engine) CloseAndWait() {
	e.Close()
	e.loopWG.Wait()
}

// SetVolume sets the playback volume (0-100).
func (e *Engine) SetVolume(level int) {
	level = min(max(level, 0), 100)
	e.mu.Lock()
	e.volumeLevel = level
	vol := e.volume
	e.mu.Unlock()

	if vol == nil {
		return
	}

	speaker.Lock()
	applyVolume(vol, level)
	speaker.Unlock()
}

func (e *Engine) loop() {
	for cmd := range e.cmdCh {
		switch cmd.kind {
		case cmdPlay:
			e.playPath(cmd.path, cmd.playbackID)
		case cmdStop:
			if e.playID.Load() == cmd.playbackID {
				e.stopCurrent()
			}
		case cmdTogglePause:
			e.togglePause()
		case cmdSeek:
			result := e.seekTo(cmd.pos)
			cmd.resp <- result
		case cmdQuit:
			e.invalidatePlayback()
			e.stopCurrent()
			e.metadataWG.Wait()
			e.analyzer.close()
			close(e.eventCh)
			return
		}
	}
}

func (e *Engine) playPath(uri string, playID uint64) {
	if e.closed.Load() || e.playID.Load() != playID {
		return
	}
	e.stopCurrent()

	e.mu.Lock()
	if e.closed.Load() || e.playID.Load() != playID {
		e.mu.Unlock()
		return
	}
	playCtx, playCancel := context.WithCancel(e.ctx)
	e.playCancel = playCancel
	e.mu.Unlock()

	entry, err := e.lib.EntryFromPath(uri)
	if err != nil {
		e.sendEvent(Event{Type: EventTrackError, Path: uri, Err: err, PlaybackID: playID})
		return
	}
	audioSource, err := entry.Open(playCtx)
	if err != nil {
		e.sendEvent(Event{Type: EventTrackError, Path: uri, Err: err, PlaybackID: playID})
		return
	}
	streamer, format, err := decodeSource(audioSource)
	if err != nil {
		e.sendEvent(Event{Type: EventTrackError, Path: uri, Err: err, PlaybackID: playID})
		return
	}

	if playCtx.Err() != nil {
		_ = streamer.Close()
		return
	}

	if e.sampleRate == 0 {
		targetRate := e.targetRate
		buffer := targetRate.N(e.bufferDur)
		if err := speaker.Init(targetRate, buffer); err != nil {
			_ = streamer.Close()
			e.sendEvent(Event{Type: EventTrackError, Path: uri, Err: fmt.Errorf("init speaker: %w", err), PlaybackID: playID})
			return
		}
		e.sampleRate = targetRate
	}

	trackDur := durationFor(streamer, format)

	e.mu.Lock()
	if playCtx.Err() != nil {
		e.mu.Unlock()
		_ = streamer.Close()
		return
	}
	e.streamer = streamer
	playStreamer := beep.Streamer(streamer)
	if format.SampleRate != e.sampleRate {
		playStreamer = beep.Resample(e.resampleQ, format.SampleRate, e.sampleRate, streamer)
	}
	// Analyze the output-rate source signal before volume and pause controls.
	// Muting therefore does not change the spectrum, while pausing stops capture.
	e.analyzer.startPlayback(playID)
	playStreamer = e.analyzer.wrapStreamer(playStreamer)
	e.sourceRate = format.SampleRate
	e.trackDur = trackDur
	vol := &effects.Volume{Streamer: playStreamer}
	applyVolume(vol, e.volumeLevel)
	e.volume = vol
	e.ctrl = &beep.Ctrl{Streamer: vol, Paused: false}
	e.paused = false
	e.current = uri
	e.currentID = playID
	e.mu.Unlock()

	e.sendEvent(Event{Type: EventTrackStarted, Path: uri, Dur: trackDur, PlaybackID: playID})
	if audioSource.MetadataUpdates != nil {
		updates := audioSource.MetadataUpdates
		e.metadataWG.Go(func() { e.forwardSourceMetadata(playCtx, playID, uri, updates) })
	}

	speaker.Play(beep.Seq(e.ctrl, beep.Callback(func() {
		streamErr := streamer.Err()
		_ = streamer.Close()
		if e.playID.Load() != playID {
			return
		}
		if streamErr != nil {
			e.sendEvent(Event{
				Type:       EventTrackError,
				Path:       uri,
				Err:        fmt.Errorf("stream playback: %w", streamErr),
				PlaybackID: playID,
			})
			return
		}
		e.sendEvent(Event{Type: EventTrackEnded, Path: uri, PlaybackID: playID})
	})))
}

func (e *Engine) forwardSourceMetadata(ctx context.Context, playID uint64, uri string, updates <-chan library.SourceMetadata) {
	for {
		select {
		case <-ctx.Done():
			return
		case metadata, ok := <-updates:
			if !ok || e.playID.Load() != playID {
				return
			}
			e.sendEvent(Event{
				Type:       EventSourceMetadata,
				Path:       uri,
				PlaybackID: playID,
				Metadata:   metadata,
			})
		}
	}
}

func durationFor(streamer beep.StreamSeekCloser, format beep.Format) time.Duration {
	if format.SampleRate <= 0 {
		return 0
	}
	frames := streamer.Len()
	if frames <= 0 {
		return 0
	}
	return format.SampleRate.D(frames)
}

func (e *Engine) stopCurrent() {
	e.mu.Lock()
	if e.playCancel != nil {
		e.playCancel()
		e.playCancel = nil
	}
	streamer := e.streamer
	current := e.current
	currentID := e.currentID
	e.ctrl = nil
	e.streamer = nil
	e.volume = nil
	e.current = ""
	e.currentID = 0
	e.paused = false
	e.sourceRate = 0
	e.trackDur = 0
	e.mu.Unlock()

	speaker.Clear()
	e.analyzer.invalidatePlayback()
	if streamer != nil {
		_ = streamer.Close()
	}
	if current != "" {
		e.sendEvent(Event{Type: EventTrackStopped, Path: current, PlaybackID: currentID})
	}
}

func (e *Engine) togglePause() {
	e.mu.Lock()
	ctrl := e.ctrl
	current := e.current
	currentID := e.currentID
	e.mu.Unlock()

	if ctrl == nil {
		return
	}

	speaker.Lock()
	ctrl.Paused = !ctrl.Paused
	speaker.Unlock()

	e.mu.Lock()
	e.paused = ctrl.Paused
	e.mu.Unlock()

	if ctrl.Paused {
		e.sendEvent(Event{Type: EventTrackPaused, Path: current, PlaybackID: currentID})
	} else {
		e.sendEvent(Event{Type: EventTrackResumed, Path: current, PlaybackID: currentID})
	}
}

type SeekResult struct {
	Ok  bool
	Pos time.Duration
	Dur time.Duration
}

func (e *Engine) seekTo(pos time.Duration) SeekResult {
	e.mu.Lock()
	streamer := e.streamer
	rate := e.sourceRate
	dur := e.trackDur
	e.mu.Unlock()

	if streamer == nil || rate <= 0 {
		return SeekResult{Ok: false}
	}

	pos = max(pos, 0)

	// beep.StreamSeekCloser always exposes Seek and Len directly.
	// Non-seekable sources (e.g. HTTP streams) return an error from Seek.
	frames := max(rate.N(pos), 0)
	length := streamer.Len()
	if length <= 0 {
		return SeekResult{Ok: false} // Unseekable stream (e.g., live radio)
	}
	if frames >= length {
		return SeekResult{Ok: true, Dur: dur}
	}

	speaker.Lock()
	err := streamer.Seek(frames)
	if err == nil {
		e.analyzer.resetGeneration(e.playID.Load())
	}
	speaker.Unlock()
	if err != nil {
		return SeekResult{Ok: false}
	}

	return SeekResult{Ok: true, Pos: rate.D(frames), Dur: dur}
}

func (e *Engine) sendEvent(event Event) {
	if e.closed.Load() {
		return
	}
	select {
	case e.eventCh <- event:
	default:
	}
}

func applyVolume(vol *effects.Volume, level int) {
	if level <= 0 {
		vol.Silent = true
		vol.Volume = 0
		vol.Base = 2
		return
	}
	vol.Silent = false
	vol.Base = 2
	vol.Volume = volumeToExponent(level)
}

func volumeToExponent(level int) float64 {
	if level <= 1 {
		return -3
	}
	minExp := -3.0
	return minExp + (float64(level-1) * (0 - minExp) / 99)
}

func (e *Engine) invalidatePlayback() uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	id := e.playID.Add(1)
	if e.playCancel != nil {
		e.playCancel()
	}
	return id
}
