package track_info

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/bpicode/tmus/internal/app/core"
	"github.com/bpicode/tmus/internal/app/library"
	"github.com/bpicode/tmus/internal/ui/components/sanitize"
	"github.com/bpicode/tmus/internal/ui/components/truncate"
	"github.com/bpicode/tmus/internal/ui/theme"
	"github.com/charmbracelet/colorprofile"
)

const defaultArtworkAspect = 2.0

type Model struct {
	show            bool
	width           int
	height          int
	trackID         uint64
	trackPath       string
	loading         bool
	err             string
	viewport        viewport.Model
	artwork         image.Image
	artworkErr      error
	artworkAspect   float64
	artworkDisabled bool
	imageSupport    tea.ImageSupportMsg
	monochrome      bool
	data            library.Metadata
	app             *core.App
	styles          styles
}

type Config struct {
	Theme           theme.Theme
	ArtworkAspect   float64
	ArtworkRenderer string
	App             *core.App
}

func NewModel(cfg Config) *Model {
	artworkAspect := cfg.ArtworkAspect
	if artworkAspect <= 0 {
		artworkAspect = defaultArtworkAspect
	}
	vp := viewport.New()
	vp.LeftGutterFunc = viewport.NoGutter
	return &Model{
		viewport:        vp,
		artworkAspect:   artworkAspect,
		artworkDisabled: cfg.ArtworkRenderer == "none",
		app:             cfg.App,
		styles:          newStyles(cfg.Theme),
	}
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (*Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ImageSupportMsg:
		m.imageSupport = msg
	case tea.ColorProfileMsg:
		m.monochrome = msg.Profile <= colorprofile.Ascii
	case tea.KeyPressMsg:
		return m.handleKeyPressMsg(msg)
	case core.MetadataEvent:
		m.handleMetadataEvent(msg)
	}
	return m, nil, false
}

func (m *Model) handleMetadataEvent(event core.MetadataEvent) {
	if !m.show || event.TrackID != m.trackID || event.Path != m.trackPath || event.Scope != core.MetadataExtended {
		return
	}
	m.loading = false
	if event.Err != nil {
		m.err = event.Err.Error()
		return
	}
	m.err = ""
	m.data = event.Metadata
	m.artwork, m.artworkErr = nil, nil
	if pic := m.data.Picture; !m.artworkDisabled && pic != nil {
		m.artwork, _, m.artworkErr = image.Decode(bytes.NewReader(pic.Data))
	}
}

func (m *Model) handleKeyPressMsg(msg tea.KeyPressMsg) (*Model, tea.Cmd, bool) {
	if !m.show {
		return m, nil, false
	}
	switch msg.String() {
	case "q", "esc", "i":
		m.Show(false)
		return m, nil, true
	case "up", "k":
		m.viewport.ScrollUp(1)
		return m, nil, true
	case "down", "j":
		m.viewport.ScrollDown(1)
		return m, nil, true
	case "pgup", "pageup":
		m.viewport.PageUp()
		return m, nil, true
	case "pgdown", "pagedown":
		m.viewport.PageDown()
		return m, nil, true
	case "home", "pos1":
		m.viewport.GotoTop()
		return m, nil, true
	case "end":
		m.viewport.GotoBottom()
		return m, nil, true
	default:
		return m, nil, false
	}
}

func (m *Model) Show(show bool) {
	if show {
		state := m.app.State()
		if len(state.Playlist) == 0 {
			m.Show(false)
			return
		}
		cursor := state.Playing
		if state.Cursor != -1 {
			cursor = state.Cursor
		}
		if cursor < 0 || cursor >= len(state.Playlist) {
			m.Show(false)
			return
		}
		track := state.Playlist[cursor]
		if track.ID == 0 || track.Path == "" {
			m.Show(false)
			return
		}
		if m.show && track.ID == m.trackID && track.Path == m.trackPath {
			return
		}

		m.show = true
		m.trackID = track.ID
		m.trackPath = track.Path
		m.loading = true
		m.err = ""
		m.viewport.GotoTop()
		m.data = library.Metadata{}
		_ = m.app.Dispatch(core.Command{
			Type:    core.CmdRequestMetadata,
			TrackID: track.ID,
			Path:    track.Path,
			Scope:   core.MetadataExtended,
		})
	} else {
		m.show = false
		m.trackID = 0
		m.trackPath = ""
		m.loading = false
		m.err = ""
		m.viewport.GotoTop()
		m.data = library.Metadata{}
	}
	m.artwork, m.artworkErr = nil, nil
}

func (m *Model) Visible() bool {
	return m.show
}

// View renders the track panel and places the artwork relative to the panel.
func (m *Model) View() (string, tea.Image) {
	if m.width < 1 || m.height < 1 {
		return "", tea.Image{}
	}
	contentWidth, contentHeight := m.innerSize()
	if contentHeight < 1 || contentWidth < 1 {
		return m.styles.panel.Width(m.width).Height(m.height).Render(""), tea.Image{}
	}

	header := m.headerLines(contentWidth)
	headerHeight := min(len(header), contentHeight)
	header = header[:headerHeight]
	headerBlock := lipgloss.NewStyle().Width(contentWidth).Height(headerHeight).Render(strings.Join(header, "\n"))
	if contentHeight <= headerHeight {
		return m.styles.panel.Width(m.width).Height(m.height).Render(headerBlock), tea.Image{}
	}

	areaHeight := contentHeight - headerHeight
	fields := metadataFields(m.data)
	leftWidth, rightWidth, gap := metadataColumnWidths(contentWidth, areaHeight, fields, m.artworkAspect)

	rightLines := m.rightLines(rightWidth, fields)
	m.viewport.SetWidth(max(rightWidth, 0))
	m.viewport.SetHeight(max(areaHeight, 0))
	m.viewport.SetContentLines([]string{truncate.Right{}.MaxWidth(rightWidth).Render(rightLines)})

	leftBlock, artwork := m.artworkView(leftWidth, areaHeight, headerHeight)
	rightBlock := ""
	if rightWidth > 0 {
		rightBlock = lipgloss.NewStyle().Width(rightWidth).Height(areaHeight).Render(m.viewport.View())
	}
	gapBlock := ""
	if gap > 0 {
		gapBlock = lipgloss.NewStyle().Width(gap).Height(areaHeight).Render("")
	}

	body := leftBlock
	if rightWidth > 0 {
		if gapBlock != "" {
			body = lipgloss.JoinHorizontal(lipgloss.Top, leftBlock, gapBlock, rightBlock)
		} else {
			body = lipgloss.JoinHorizontal(lipgloss.Top, leftBlock, rightBlock)
		}
	}

	inner := lipgloss.JoinVertical(lipgloss.Left, headerBlock, body)
	return m.styles.panel.Width(m.width).Height(m.height).Render(inner), artwork
}

func (m *Model) innerSize() (int, int) {
	contentWidth := max(m.width-m.styles.panel.GetHorizontalFrameSize(), 0)
	contentHeight := max(m.height-m.styles.panel.GetVerticalFrameSize(), 0)
	return contentWidth, contentHeight
}

func (m *Model) artworkView(width, height, headerHeight int) (string, tea.Image) {
	if width < 1 {
		return "", tea.Image{}
	}
	style := m.styles.artwork.Width(width).Height(height)
	innerWidth := width - style.GetHorizontalFrameSize()
	innerHeight := height - style.GetVerticalFrameSize()
	if innerWidth < 1 || innerHeight < 1 {
		return style.Render(""), tea.Image{}
	}
	var label string
	switch {
	case m.artworkErr != nil:
		label = "Decode failed: " + m.artworkErr.Error()
	case m.artwork == nil || m.artwork.Bounds().Empty():
		label = "No artwork"
	case m.monochrome && m.imageSupport.Protocol == tea.ImageProtocolHalfBlocks:
		label = "Artwork needs terminal colors"
	default:
		cols, rows := fittedArtworkSize(m.artwork.Bounds().Size(), innerWidth, innerHeight, m.imageSupport)
		frameWidth := cols + style.GetHorizontalFrameSize()
		frameHeight := rows + style.GetVerticalFrameSize()
		frame := style.Width(frameWidth).Height(frameHeight).Render("")
		block := lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, frame)
		return block, tea.Image{
			Image:  m.artwork,
			X:      m.styles.panel.GetPaddingLeft() + (width-frameWidth)/2 + style.GetBorderLeftSize(),
			Y:      m.styles.panel.GetPaddingTop() + headerHeight + (height-frameHeight)/2 + style.GetBorderTopSize(),
			Width:  cols,
			Height: rows,
		}
	}
	label = truncate.Right{}.MaxWidth(innerWidth).Render(sanitize.TerminalText(label))
	return style.Render(lipgloss.Place(innerWidth, innerHeight, lipgloss.Center, lipgloss.Center, label)), tea.Image{}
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

func (m *Model) headerLines(maxWidth int) []string {
	lines := make([]string, 0, 2)
	if m.trackPath != "" {
		lines = append(lines, truncate.Right{Style: m.styles.subtitle}.MaxWidth(maxWidth).Render(sanitize.TerminalText(m.trackPath)))
	}
	lines = append(lines, "")
	return lines
}

func (m *Model) rightLines(maxWidth int, fields []field) string {
	if maxWidth < 1 {
		return ""
	}
	switch {
	case m.loading:
		return m.styles.subtitle.Render("Loading...")
	case m.err != "":
		return m.styles.error.Render(sanitize.TerminalText(m.err))
	default:
		return m.metadataFieldLines(fields)
	}
}

func formatYear(year int) string {
	if year == 0 {
		return ""
	}
	return strconv.Itoa(year)
}

func formatPicture(pic *library.Picture) string {
	if pic == nil {
		return ""
	}
	label := pic.MIMEType
	if label == "" {
		label = "embedded"
	}
	if pic.Description != "" {
		label = fmt.Sprintf("%s - %s", label, pic.Description)
	}
	return fmt.Sprintf("%s (%d bytes)", label, len(pic.Data))
}

func normalizeMetadataValue(value string) string {
	value = sanitize.TerminalText(value)
	if value == "" {
		return "-"
	}
	return strings.Join(strings.Fields(value), " ")
}

type field struct {
	label string
	value string
}

func metadataFields(meta library.Metadata) []field {
	return []field{
		{label: "Title", value: meta.Title},
		{label: "Artist", value: meta.Artist},
		{label: "Album", value: meta.Album},
		{label: "Album artist", value: meta.AlbumArtist},
		{label: "Composer", value: meta.Composer},
		{label: "Genre", value: meta.Genre},
		{label: "Year", value: formatYear(meta.Year)},
		{label: "Picture", value: formatPicture(meta.Picture)},
	}
}

func (m *Model) metadataFieldLines(fields []field) string {
	maxKW := maxKeyWidth(fields)
	lines := make([]string, 0, len(fields))
	for _, f := range fields {
		labelPadding := strings.Repeat(" ", max(maxKW-len(f.label), 0))
		label := fmt.Sprintf("%s:%s", f.label, labelPadding)
		label = m.styles.metadataKey.Render(label)
		value := normalizeMetadataValue(f.value)
		line := fmt.Sprintf("%s %s", label, value)
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func maxKeyWidth(fields []field) int {
	maxKW := 0
	for _, f := range fields {
		label := f.label + ":"
		width := lipgloss.Width(label)
		maxKW = max(maxKW, width)
	}
	return maxKW
}

func metadataColumnWidths(contentWidth, areaHeight int, fields []field, aspect float64) (leftWidth, rightWidth, gap int) {
	if contentWidth < 1 {
		return 0, 0, 0
	}
	gap = 2
	if contentWidth <= gap+1 {
		return contentWidth, 0, 0
	}
	available := contentWidth - gap
	leftMin := 10
	minValue := 8
	rightMin := max(20, maxKeyWidth(fields)+1+minValue)

	leftWidth = max(available-rightMin, leftMin)
	if areaHeight > 0 {
		maxLeft := max(1, int(float64(areaHeight)*aspect))
		leftWidth = min(leftWidth, maxLeft)
	}
	leftWidth = min(leftWidth, available-1)
	if leftWidth < 1 {
		leftWidth = 0
		rightWidth = contentWidth
		gap = 0
		return leftWidth, rightWidth, gap
	}

	rightWidth = available - leftWidth
	if rightWidth < 1 {
		rightWidth = 1
		leftWidth = available - rightWidth
	}
	return leftWidth, rightWidth, gap
}
