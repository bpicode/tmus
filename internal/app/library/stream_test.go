package library

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseShortcut(t *testing.T) {
	const url = "https://somafm.com/groovesalad.pls"
	tests := []struct {
		name    string
		parse   func(io.Reader) (string, error)
		content string
		wantURL string
		wantErr error
	}{
		{"url/standard", parseURLShortcut, "[InternetShortcut]\nURL=" + url + "\n", url, nil},
		{"url/case-insensitive", parseURLShortcut, "[internetshortcut]\nurl=" + url + "\n", url, nil},
		{"url/without section header", parseURLShortcut, "URL=" + url + "\n", url, nil},
		{"url/empty", parseURLShortcut, "", "", os.ErrNotExist},
		{"stream/standard", parseStreamShortcut, url + "\n", url, nil},
		{"stream/comments and empty lines", parseStreamShortcut, "# SomaFM Groove Salad\n// Alternative comment\n\n" + url + "\n", url, nil},
		{"stream/empty", parseStreamShortcut, "\n", "", os.ErrNotExist},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.parse(strings.NewReader(tt.content))
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantURL, got)
		})
	}
}
