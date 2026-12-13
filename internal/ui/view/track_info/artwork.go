package track_info

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bpicode/tmus/internal/app/library"
	"github.com/bpicode/tmus/internal/ui/components/sanitize"
	"github.com/bpicode/tmus/internal/ui/components/truncate"
)

type artwork struct {
	picture   image.Image
	decodeErr error
}

func (m *Model) setArtwork(pic *library.Picture) {
	m.artwork = artwork{}
	if !m.hideArtwork && pic != nil {
		m.artwork.picture, _, m.artwork.decodeErr = image.Decode(bytes.NewReader(pic.Data))
	}
}

// artworkView returns the frame and an image positioned within the artwork column.
func (m *Model) artworkView(width, height int) (string, tea.Image) {
	if width < 1 {
		return "", tea.Image{}
	}
	style := m.styles.artwork
	horizontalFrame, verticalFrame := style.GetFrameSize()
	innerWidth, innerHeight := width-horizontalFrame, height-verticalFrame
	if innerWidth < 1 || innerHeight < 1 {
		return style.Width(width).Height(height).Render(""), tea.Image{}
	}
	if label := m.artworkPlaceholder(); label != "" {
		label = truncate.Right{}.MaxWidth(innerWidth).Render(sanitize.TerminalText(label))
		label = lipgloss.Place(innerWidth, innerHeight, lipgloss.Center, lipgloss.Center, label)
		return style.Width(width).Height(height).Render(label), tea.Image{}
	}

	picture := m.artwork.picture
	cols, rows := fittedArtworkSize(picture.Bounds().Size(), innerWidth, innerHeight, m.imageSupport)
	frameWidth, frameHeight := cols+horizontalFrame, rows+verticalFrame
	left, top := (width-frameWidth)/2, (height-frameHeight)/2
	frame := style.Width(frameWidth).Height(frameHeight).Render("")
	block := lipgloss.NewStyle().Width(width).Height(height).PaddingTop(top).PaddingLeft(left).Render(frame)
	return block, tea.Image{
		Image:  picture,
		X:      left + style.GetBorderLeftSize(),
		Y:      top + style.GetBorderTopSize(),
		Width:  cols,
		Height: rows,
	}
}

func (m *Model) artworkPlaceholder() string {
	switch {
	case m.artwork.decodeErr != nil:
		return "Decode failed: " + m.artwork.decodeErr.Error()
	case m.artwork.picture == nil || m.artwork.picture.Bounds().Empty():
		return "No artwork"
	case m.monochrome && m.imageSupport.Protocol == tea.ImageProtocolHalfBlocks:
		return "Artwork needs terminal colors"
	default:
		return ""
	}
}

// fittedArtworkSize rounds up to the cells touched by the contained picture.
func fittedArtworkSize(picture image.Point, cols, rows int, support tea.ImageSupportMsg) (int, int) {
	cellWidth, cellHeight := support.CellWidth, support.CellHeight
	if cellWidth <= 0 || cellHeight <= 0 {
		cellWidth, cellHeight = 1, 2 // Bubble Tea's default cell proportions.
	}
	width := float64(picture.X) * float64(cellHeight)
	height := float64(picture.Y) * float64(cellWidth)
	if fittedRows := float64(cols) * height / width; fittedRows <= float64(rows) {
		return cols, int(math.Ceil(fittedRows))
	}
	return int(math.Ceil(float64(rows) * width / height)), rows
}
