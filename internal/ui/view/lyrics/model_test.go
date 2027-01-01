package lyrics

import (
	"testing"
	"time"

	applyrics "github.com/bpicode/tmus/internal/app/lyrics"
	"github.com/stretchr/testify/assert"
)

func TestLyricTiming(t *testing.T) {
	lines := []applyrics.Line{
		{Text: "untimed"},
		{Text: "third", Time: 3 * time.Second, HasTime: true},
		{Text: "first", Time: time.Second, HasTime: true},
		{Text: "second", Time: 2250 * time.Millisecond, HasTime: true},
		{Text: "second duplicate", Time: 2250 * time.Millisecond, HasTime: true},
	}

	tests := []struct {
		name      string
		elapsed   time.Duration
		wantIndex int
		wantDelay time.Duration
	}{
		{"before first", 250 * time.Millisecond, -1, 750 * time.Millisecond},
		{"halfway to first", 500 * time.Millisecond, -1, 500 * time.Millisecond},
		{"within update interval", 995 * time.Millisecond, -1, 100 * time.Millisecond},
		{"at first", time.Second, 2, 1250 * time.Millisecond},
		{"between lines", 2 * time.Second, 2, 250 * time.Millisecond},
		{"at duplicate timestamp", 2250 * time.Millisecond, 4, 750 * time.Millisecond},
		{"duplicate timestamp uses later line", 2500 * time.Millisecond, 4, 500 * time.Millisecond},
		{"at unsorted last line", 3 * time.Second, 1, 0},
		{"after last", 4 * time.Second, 1, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantIndex, activeLyricIndex(lines, tt.elapsed))
			delay, ok := nextLyricDelay(lines, tt.elapsed)
			assert.Equal(t, tt.wantDelay > 0, ok)
			assert.Equal(t, tt.wantDelay, delay)
		})
	}
}

func TestNextLyricDelayWithNoTimedLines(t *testing.T) {
	lines := []applyrics.Line{{Text: "first"}, {Text: "second"}}

	delay, ok := nextLyricDelay(lines, 0)

	assert.False(t, ok)
	assert.Zero(t, delay)
}

func TestModelIgnoresStaleLineTick(t *testing.T) {
	m := &Model{lineTickGeneration: 2}

	got, cmd, stop := m.Update(lineTickMsg{generation: 1})

	assert.Same(t, m, got)
	assert.Nil(t, cmd)
	assert.False(t, stop)
	assert.Equal(t, uint64(2), m.lineTickGeneration)
}

func TestLineTickCmdReturnsMessage(t *testing.T) {
	cancel := make(chan struct{})

	msg := lineTickCmd(0, 7, cancel)()

	assert.Equal(t, lineTickMsg{generation: 7}, msg)
}

func TestLineTickCmdCanBeCanceled(t *testing.T) {
	cancel := make(chan struct{})
	close(cancel)

	msg := lineTickCmd(time.Hour, 7, cancel)()

	assert.Nil(t, msg)
}

func TestInvalidateLineTickCancelsPendingCommand(t *testing.T) {
	cancel := make(chan struct{})
	m := &Model{lineTickGeneration: 2, lineTickCancel: cancel}

	m.invalidateLineTick()

	assert.Equal(t, uint64(3), m.lineTickGeneration)
	assert.Nil(t, m.lineTickCancel)
	assert.True(t, channelClosed(cancel))
}

func channelClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
