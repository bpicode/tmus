package track_info

import (
	"fmt"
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

type Model struct {
	width        int
	height       int
	trackID      uint64
	trackPath    string
	loading      bool
	err          string
	viewport     viewport.Model
	artwork      artwork
	hideArtwork  bool
	imageSupport tea.ImageSupportMsg
	monochrome   bool
	data         library.Metadata
	app          *core.App
	styles       styles
}

type Config struct {
	Theme       theme.Theme
	HideArtwork bool
	App         *core.App
}

func NewModel(cfg Config) *Model {
	vp := viewport.New()
	vp.LeftGutterFunc = viewport.NoGutter
	return &Model{
		viewport:    vp,
		hideArtwork: cfg.HideArtwork,
		app:         cfg.App,
		styles:      newStyles(cfg.Theme),
	}
}

// Update applies terminal and metadata messages and scrolls the active panel.
func (m *Model) Update(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ImageSupportMsg:
		m.imageSupport = msg
	case tea.ColorProfileMsg:
		m.monochrome = msg.Profile <= colorprofile.Ascii
	case tea.KeyPressMsg:
		m.handleKeyPressMsg(msg)
	case core.MetadataEvent:
		m.handleMetadataEvent(msg)
	}
}

func (m *Model) handleMetadataEvent(event core.MetadataEvent) {
	if !m.Visible() || event.TrackID != m.trackID || event.Path != m.trackPath || event.Scope != core.MetadataExtended {
		return
	}
	m.loading = false
	if event.Err != nil {
		m.err = event.Err.Error()
		return
	}
	m.err = ""
	m.data = event.Metadata
	m.setArtwork(m.data.Picture)
}

func (m *Model) handleKeyPressMsg(msg tea.KeyPressMsg) {
	if !m.Visible() {
		return
	}
	switch msg.String() {
	case "up", "k":
		m.viewport.ScrollUp(1)
	case "down", "j":
		m.viewport.ScrollDown(1)
	case "pgup", "pageup":
		m.viewport.PageUp()
	case "pgdown", "pagedown":
		m.viewport.PageDown()
	case "home", "pos1":
		m.viewport.GotoTop()
	case "end":
		m.viewport.GotoBottom()
	}
}

// Show loads the selected track or clears the panel when it is hidden.
func (m *Model) Show(show bool) {
	var track core.Track
	if show {
		state := m.app.State()
		cursor := state.Cursor
		if cursor == -1 {
			cursor = state.Playing
		}
		if cursor >= 0 && cursor < len(state.Playlist) {
			if selected := state.Playlist[cursor]; selected.ID != 0 && selected.Path != "" {
				track = selected
			}
		}
	}
	if track.ID == m.trackID && track.Path == m.trackPath {
		return
	}
	m.trackID, m.trackPath = track.ID, track.Path
	m.loading = m.Visible()
	m.err = ""
	m.viewport.GotoTop()
	m.data = library.Metadata{}
	m.artwork = artwork{}
	if m.loading {
		_ = m.app.Dispatch(core.Command{
			Type:    core.CmdRequestMetadata,
			TrackID: track.ID,
			Path:    track.Path,
			Scope:   core.MetadataExtended,
		})
	}
}

// Visible reports whether the panel represents a selected track.
func (m *Model) Visible() bool {
	return m.trackID != 0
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
	leftWidth, rightWidth, gap := metadataColumnWidths(contentWidth, areaHeight, fields)

	rightLines := m.rightLines(rightWidth, fields)
	m.viewport.SetWidth(rightWidth)
	m.viewport.SetHeight(areaHeight)
	m.viewport.SetContentLines([]string{truncate.Right{}.MaxWidth(rightWidth).Render(rightLines)})

	leftBlock, cover := m.artworkView(leftWidth, areaHeight)
	if cover.Image != nil {
		cover.X += m.styles.panel.GetPaddingLeft()
		cover.Y += m.styles.panel.GetPaddingTop() + headerHeight
	}
	body := leftBlock
	if rightWidth > 0 {
		rightBlock := lipgloss.NewStyle().Width(rightWidth).Height(areaHeight).Render(m.viewport.View())
		gapBlock := lipgloss.NewStyle().Width(gap).Height(areaHeight).Render("")
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftBlock, gapBlock, rightBlock)
	}

	inner := lipgloss.JoinVertical(lipgloss.Left, headerBlock, body)
	return m.styles.panel.Width(m.width).Height(m.height).Render(inner), cover
}

func (m *Model) innerSize() (int, int) {
	contentWidth := max(m.width-m.styles.panel.GetHorizontalFrameSize(), 0)
	contentHeight := max(m.height-m.styles.panel.GetVerticalFrameSize(), 0)
	return contentWidth, contentHeight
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

func metadataColumnWidths(contentWidth, areaHeight int, fields []field) (int, int, int) {
	const gap = 2
	const artworkColumnsPerRow = 2
	if contentWidth <= gap+1 {
		return contentWidth, 0, 0
	}
	available := contentWidth - gap
	leftMin := 10
	minValue := 8
	rightMin := max(20, maxKeyWidth(fields)+1+minValue)

	leftWidth := min(max(available-rightMin, leftMin), available-1, artworkColumnsPerRow*areaHeight)
	return leftWidth, available - leftWidth, gap
}
