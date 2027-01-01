package truncate

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
)

func TestTruncate(t *testing.T) {
	style := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightCyan)
	tests := []struct {
		name        string
		input       string
		width       int
		left, right string
	}{
		{"spare width", "foobar", 10, "foobar", "foobar"},
		{"exact fit", "foobar", 6, "foobar", "foobar"},
		{"truncated", "foobar", 5, "…obar", "foob…"},
		{"ellipsis only", "foobar", 1, "…", "…"},
		{"zero width", "foobar", 0, "", ""},
		{"negative width", "foobar", -1, "", ""},
		{"large negative width", "foobar", -42, "", ""},
		{"multiple lines", "foobar\nfoo\nbar\nbarbaz", 3, "…ar\nfoo\nbar\n…az", "fo…\nfoo\nbar\nba…"},
		{"styled text", style.Render("colored text"), 10, style.Render("…ored text"), style.Render("colored t…")},
		{"styled lines", style.Render("foobar\nbarbaz"), 4, style.Render("…bar\n…baz"), style.Render("foo…\nbar…")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			left := Left{Style: lipgloss.NewStyle()}.MaxWidth(tt.width)
			right := Right{Style: lipgloss.NewStyle()}.MaxWidth(tt.width)
			assert.Equal(t, tt.left, left.Render(tt.input), "left")
			assert.Equal(t, tt.right, right.Render(tt.input), "right")
		})
	}
}
