package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWindowSizeUpdatesListLayout(t *testing.T) {
	for _, tt := range []struct {
		name string
		size tea.WindowSizeMsg
		want layout
	}{
		{"normal", tea.WindowSizeMsg{Width: 80, Height: 10}, layout{innerWidth: 78, bodyHeight: 7}},
		{"clamped", tea.WindowSizeMsg{Width: 1, Height: 1}, layout{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel(Config{Cwd: t.TempDir()})
			_, _, _ = m.Update(tt.size)

			assert.Equal(t, tt.want, m.layout)
			assert.Equal(t, tt.want.innerWidth, m.list.Width())
			assert.Equal(t, tt.want.bodyHeight, m.list.Height())
		})
	}
}

func TestPopulatedViewFitsAssignedSize(t *testing.T) {
	dir := t.TempDir()
	m := NewModel(Config{Cwd: dir})
	for i := range 30 {
		path := filepath.Join(dir, fmt.Sprintf("track-%02d.mp3", i))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		entry, err := m.lib.EntryFromPath(path)
		require.NoError(t, err)
		m.entries = append(m.entries, entry)
	}
	m.updateListItems(0)

	const width = 80
	for height := 7; height <= 40; height++ {
		t.Run(fmt.Sprintf("height %d", height), func(t *testing.T) {
			_, _, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: height})

			view := m.View()

			assert.Equal(t, width, lipgloss.Width(view))
			assert.Equal(t, height, lipgloss.Height(view))
		})
	}
}

func TestLoadingEntriesSettlesPagination(t *testing.T) {
	dir := t.TempDir()
	m := NewModel(Config{Cwd: dir})
	_, _, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	for i := range 30 {
		path := filepath.Join(dir, fmt.Sprintf("track-%02d.mp3", i))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		entry, err := m.lib.EntryFromPath(path)
		require.NoError(t, err)
		m.entries = append(m.entries, entry)
	}
	m.updateListItems(0)

	assert.Greater(t, m.list.Paginator.TotalPages, 1)
	assert.Contains(t, m.View(), "•")
}
