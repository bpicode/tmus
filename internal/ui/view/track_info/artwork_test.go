package track_info

import (
	"image"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bpicode/tmus/internal/ui/theme"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArtworkFrameWrapsImage(t *testing.T) {
	tests := []struct {
		name        string
		picture     image.Point
		cell        image.Point
		height      int
		bodyOrigin  image.Point
		artworkSize image.Point
	}{
		{"square with spare rows", image.Pt(4, 4), image.Point{}, 16, image.Pt(0, 2), image.Pt(20, 10)},
		{"square with odd spare rows", image.Pt(4, 4), image.Point{}, 15, image.Pt(0, 1), image.Pt(20, 10)},
		{"square with spare columns", image.Pt(4, 4), image.Point{}, 11, image.Pt(1, 0), image.Pt(18, 9)},
		{"odd spare column", image.Pt(19, 18), image.Point{}, 11, image.Pt(0, 0), image.Pt(19, 9)},
		{"landscape", image.Pt(6, 4), image.Point{}, 16, image.Pt(0, 3), image.Pt(20, 7)},
		{"portrait", image.Pt(4, 12), image.Point{}, 16, image.Pt(5, 0), image.Pt(10, 14)},
		{"square with taller terminal cells", image.Pt(4, 4), image.Pt(10, 25), 16, image.Pt(0, 3), image.Pt(20, 8)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel(Config{Theme: theme.Theme{Border: lipgloss.RoundedBorder()}})
			m.artwork.picture = image.NewRGBA(image.Rectangle{Max: tt.picture})
			if tt.cell != (image.Point{}) {
				m.Update(tea.ImageSupportMsg{
					Protocol: tea.ImageProtocolKitty, CellWidth: tt.cell.X, CellHeight: tt.cell.Y,
				})
			}
			block, artwork := m.artworkView(22, tt.height)
			assert.Equal(t, tt.artworkSize, image.Pt(artwork.Width, artwork.Height))
			assert.Equal(t, tt.bodyOrigin.Add(image.Pt(1, 1)), image.Pt(artwork.X, artwork.Y))
			assert.Equal(t, 22, lipgloss.Width(block))
			lines := strings.Split(block, "\n")
			require.Len(t, lines, tt.height)
			top := tt.bodyOrigin.Y
			bottom := top + tt.artworkSize.Y + 1
			require.Less(t, bottom, len(lines))
			left := strings.Repeat(" ", tt.bodyOrigin.X)
			right := strings.Repeat(" ", 22-tt.bodyOrigin.X-tt.artworkSize.X-2)
			edge := strings.Repeat("─", tt.artworkSize.X)
			assert.Equal(t, left+"╭"+edge+"╮"+right, lines[top])
			assert.Equal(t, left+"╰"+edge+"╯"+right, lines[bottom])
			for i, line := range lines {
				if i < top || i > bottom {
					assert.Empty(t, strings.TrimSpace(line))
				}
			}
		})
	}
}
