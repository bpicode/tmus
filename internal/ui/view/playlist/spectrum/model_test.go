package spectrum

import (
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/bpicode/tmus/internal/app/core"
	"github.com/bpicode/tmus/internal/app/player"
	"github.com/bpicode/tmus/internal/config"
	"github.com/bpicode/tmus/internal/ui/theme"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateAttackReleaseAndReset(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})
	now := time.Unix(100, 0)
	snapshot := core.Spectrum{PlaybackID: 1, Generation: 1, Sequence: 1}
	snapshot.Bands[0] = 1

	m.advance(snapshot, true, now)
	m.advance(snapshot, true, now.Add(attackDuration))
	wantAttack := 1 - math.Exp(-1)
	assert.InDelta(t, wantAttack, m.displayed[0], 1e-9)

	m.advance(snapshot, false, now.Add(attackDuration+releaseDuration))
	wantRelease := wantAttack * math.Exp(-1)
	assert.InDelta(t, wantRelease, m.displayed[0], 1e-9)

	reset := core.Spectrum{PlaybackID: 1, Generation: 2, Sequence: 2}
	m.advance(reset, true, now.Add(attackDuration+releaseDuration+time.Millisecond))
	assert.Zero(t, m.displayed)
}

func TestPausedSnapshotRequiresFreshSequence(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})
	now := time.Unix(100, 0)
	snapshot := core.Spectrum{PlaybackID: 1, Generation: 1, Sequence: 8}
	snapshot.Bands[0] = 1

	m.advance(snapshot, true, now)
	m.advance(snapshot, true, now.Add(attackDuration))
	snapshot.Sequence++
	m.advance(snapshot, false, now.Add(2*attackDuration))
	snapshot.Sequence++ // May have completed from samples captured before pause.
	m.advance(snapshot, true, now.Add(3*attackDuration))
	assert.Zero(t, m.targets[0])

	snapshot.Sequence++
	m.advance(snapshot, true, now.Add(4*attackDuration))
	assert.Equal(t, 1.0, m.targets[0])

	stale := snapshot
	stale.Sequence--
	stale.Bands[0] = 0.25
	m.advance(stale, true, now.Add(5*attackDuration))
	assert.Equal(t, 1.0, m.targets[0])
}

func TestViewUsesStackedEighthBlocks(t *testing.T) {
	tests := []struct {
		name  string
		value float64
		want  string
	}{
		{name: "empty", want: " \n "},
		{name: "bottom row", value: 0.5, want: " \n█"},
		{name: "crosses into top row", value: 9.0 / 16, want: "▁\n█"},
		{name: "full", value: 1, want: "█\n█"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel("", nil, 0, theme.Theme{})
			m.UpdateSize(1)
			for i := range m.displayed {
				m.displayed[i] = tt.value
			}
			assert.Equal(t, tt.want, m.View(2))
		})
	}
}

func TestViewWidthAndNarrowBandCombination(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})
	m.displayed[0] = 1

	combined := m.combinedLevels(1)
	power := (1 + float64(len(m.displayed)-1)*math.Pow(10, displayFloorDB/10)) / float64(len(m.displayed))
	wantCombined := (10*math.Log10(power) - displayFloorDB) / -displayFloorDB
	assert.InDelta(t, wantCombined, combined[0], 1e-12)

	for _, width := range []int{1, 8, len(m.displayed), len(m.displayed) + 15, 100} {
		m.UpdateSize(width)
		view := m.View(2)
		wantWidth := min(width, len(m.displayed))
		for row, line := range strings.Split(view, "\n") {
			assert.Equalf(t, wantWidth, lipgloss.Width(line), "row %d", row)
		}
	}
}

func TestDisplayLevelsKeepsWideViewsCompact(t *testing.T) {
	bandCount := core.SpectrumBandCount
	tests := []struct {
		name  string
		width int
		bands int
	}{
		{name: "combine narrow bands", width: bandCount - 1, bands: bandCount - 1},
		{name: "adjacent bars", width: bandCount, bands: bandCount},
		{name: "cap full-width view", width: 100, bands: bandCount},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel("", nil, 0, theme.Theme{})
			got := m.displayLevels(tt.width)
			assert.Len(t, got, tt.bands)
		})
	}
}

func TestViewDoesNotPadWideViews(t *testing.T) {
	for _, tt := range []struct {
		name  string
		label string
		width int
	}{
		{"unlabeled", "", core.SpectrumBandCount + 15},
		{"labeled", "Spectrum: ", 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel(tt.label, nil, 0, theme.Theme{})
			for i := range m.displayed {
				m.displayed[i] = 1
			}
			m.UpdateSize(tt.width)
			assert.Equal(t, tt.label+strings.Repeat("█", len(m.displayed)), m.View(1))
		})
	}
}

func TestViewAlignsLabelWithBottomRow(t *testing.T) {
	m := NewModel("Spectrum: ", nil, 0, theme.Theme{})
	m.UpdateSize(20)

	bottom := "Spectrum: " + strings.Repeat(" ", 10)
	assert.Equal(t, bottom, m.View(1))
	lines := strings.Split(m.View(2), "\n")
	require.Len(t, lines, 2)
	assert.Equal(t, strings.Repeat(" ", 20), lines[0])
	assert.Equal(t, bottom, lines[1])
	assert.Equal(t, 20, lipgloss.Width(lines[0]))
	assert.Equal(t, 20, lipgloss.Width(lines[1]))
}

func TestUpdateSizeClampsNegativeWidth(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})

	m.UpdateSize(-1)

	assert.Zero(t, m.width)
	assert.Empty(t, m.View(2))
}

func TestEnergyStylesBlendThemeAccents(t *testing.T) {
	primary := lipgloss.Color("#204060")
	secondary := lipgloss.Color("#80a0c0")
	m := NewModel("", nil, 0, theme.Theme{Primary: primary, Secondary: secondary})

	low := color.RGBAModel.Convert(m.styleForEnergy(0).GetForeground())
	middle := color.RGBAModel.Convert(m.styleForEnergy(0.5).GetForeground())
	high := color.RGBAModel.Convert(m.styleForEnergy(1).GetForeground())

	assert.Equal(t, color.RGBAModel.Convert(primary), low)
	assert.NotEqual(t, low, middle)
	assert.NotEqual(t, high, middle)
	assert.Equal(t, color.RGBAModel.Convert(secondary), high)
	assert.Equal(t, low, color.RGBAModel.Convert(m.styleForEnergy(-1).GetForeground()))
	assert.Equal(t, high, color.RGBAModel.Convert(m.styleForEnergy(2).GetForeground()))
}

func TestSettlingThreshold(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})
	assert.False(t, m.settling())
	m.displayed[0] = settledLevel
	assert.True(t, m.settling())
}

func TestAdvanceClampsSnapshotLevels(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})
	snapshot := core.Spectrum{PlaybackID: 1, Generation: 1, Sequence: 1}
	snapshot.Bands[0] = -1
	snapshot.Bands[1] = 2

	m.advance(snapshot, true, time.Unix(100, 0))

	assert.Zero(t, m.targets[0])
	assert.Equal(t, 1.0, m.targets[1])
}

func TestTickInterval(t *testing.T) {
	tests := []struct {
		name string
		fps  int
		want time.Duration
	}{
		{name: "capped at thirty", fps: 60, want: time.Second / 30},
		{name: "uses lower configured fps", fps: 12, want: time.Second / 12},
		{name: "clamps invalid low fps", fps: 0, want: time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel("", nil, tt.fps, theme.Theme{})
			assert.Equal(t, tt.want, m.tickInterval())
		})
	}
}

func TestScheduleTickInvalidatesEarlierTick(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})
	firstMsg := m.scheduleTick(0)()
	secondMsg := m.scheduleTick(0)()
	require.IsType(t, tickMsg{}, firstMsg)
	require.IsType(t, tickMsg{}, secondMsg)
	first := firstMsg.(tickMsg)
	second := secondMsg.(tickMsg)

	assert.NotEqual(t, first.generation, second.generation)
	assert.Equal(t, m.tickGeneration, second.generation)
}

func TestUpdateIgnoresStaleTick(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})
	m.tickGeneration = 2

	_, cmd := m.Update(tickMsg{at: time.Now(), generation: 1})

	assert.Nil(t, cmd)
}

func TestTickRescheduling(t *testing.T) {
	tests := []struct {
		name     string
		playing  bool
		level    float64
		wantTick bool
	}{
		{name: "idle"},
		{name: "playing", playing: true, wantTick: true},
		{name: "settling", level: 1, wantTick: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, app := newTickTestModel(t, 60)
			if tt.playing {
				app.HandlePlayerEvent(player.Event{Type: player.EventTrackStarted, PlaybackID: 1})
			}
			got := m.scheduleTick(0)()
			require.IsType(t, tickMsg{}, got)
			msg := got.(tickMsg)
			if tt.level > 0 {
				m.displayed[0] = tt.level
				m.lastUpdate = msg.at.Add(-releaseDuration)
			}

			_, cmd := m.Update(msg)

			assert.Equal(t, tt.wantTick, cmd != nil)
			if tt.level > 0 {
				assert.Less(t, m.displayed[0], tt.level)
			}
		})
	}
}

func TestPlaybackEventRestartsTick(t *testing.T) {
	m := NewModel("", nil, 0, theme.Theme{})

	_, cmd := m.Update(core.StateEvent{Changes: core.StateChangePlaying})

	require.NotNil(t, cmd)
	assert.IsType(t, tickMsg{}, cmd())
}

func newTickTestModel(t *testing.T, fps int) (*Model, *core.App) {
	t.Helper()
	cfg := config.Default()
	cfg.Cache.Dir = t.TempDir()
	cfg.Lyrics.LrcLib.Enabled = false
	app := core.New(cfg)
	t.Cleanup(app.ShutdownAndWait)
	return NewModel("", app, fps, theme.Theme{}), app
}
