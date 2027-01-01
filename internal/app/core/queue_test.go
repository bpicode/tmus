package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type queueCase struct {
	name string
	in   QueueInput
	next QueueDecision
	prev QueueDecision
}

func testQueueDecisions(t *testing.T, strategy QueueStrategy, tests []queueCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.next, strategy.Next(tt.in), "Next")
			assert.Equal(t, tt.prev, strategy.Prev(tt.in), "Prev")
		})
	}
}

func TestLinearStrategy(t *testing.T) {
	testQueueDecisions(t, LinearStrategy{}, []queueCase{
		{"empty playlist", QueueInput{PlaylistLen: 0, Playing: -1}, QueueNoop(), QueueNoop()},
		{"start playing", QueueInput{PlaylistLen: 3, Playing: -1}, QueuePlay(0), QueuePlay(0)},
		{"first track", QueueInput{PlaylistLen: 20, Playing: 0}, QueuePlay(1), QueueNoop()},
		{"second track", QueueInput{PlaylistLen: 15, Playing: 1}, QueuePlay(2), QueuePlay(0)},
		{"middle track", QueueInput{PlaylistLen: 15, Playing: 6}, QueuePlay(7), QueuePlay(5)},
		{"last track", QueueInput{PlaylistLen: 20, Playing: 19}, QueueStop(), QueuePlay(18)},
	})
}

func TestRepeatAllStrategy(t *testing.T) {
	testQueueDecisions(t, RepeatAllStrategy{}, []queueCase{
		{"empty playlist", QueueInput{PlaylistLen: 0, Playing: -1}, QueueNoop(), QueueNoop()},
		{"start playing", QueueInput{PlaylistLen: 3, Playing: -1}, QueuePlay(0), QueuePlay(0)},
		{"first track", QueueInput{PlaylistLen: 20, Playing: 0}, QueuePlay(1), QueuePlay(19)},
		{"second track", QueueInput{PlaylistLen: 15, Playing: 1}, QueuePlay(2), QueuePlay(0)},
		{"middle track", QueueInput{PlaylistLen: 15, Playing: 6}, QueuePlay(7), QueuePlay(5)},
		{"last track", QueueInput{PlaylistLen: 20, Playing: 19}, QueuePlay(0), QueuePlay(18)},
	})
}

func TestRepeatOneStrategy(t *testing.T) {
	testQueueDecisions(t, RepeatOneStrategy{}, []queueCase{
		{"empty playlist", QueueInput{PlaylistLen: 0, Playing: -1}, QueueNoop(), QueueNoop()},
		{"start playing", QueueInput{PlaylistLen: 3, Playing: -1}, QueuePlay(0), QueuePlay(0)},
		{"current track", QueueInput{PlaylistLen: 15, Playing: 7}, QueuePlay(7), QueuePlay(7)},
	})
}

func TestStopAfterCurrentStrategy(t *testing.T) {
	testQueueDecisions(t, StopAfterCurrentStrategy{}, []queueCase{
		{"empty playlist", QueueInput{PlaylistLen: 0, Playing: -1}, QueueNoop(), QueueNoop()},
		{"start playing", QueueInput{PlaylistLen: 3, Playing: -1}, QueueNoop(), QueuePlay(0)},
		{"current track", QueueInput{PlaylistLen: 15, Playing: 7}, QueueStop(), QueuePlay(6)},
	})
}
