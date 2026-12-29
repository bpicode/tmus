package view

import (
	"cmp"
	"os"
	"path/filepath"

	"github.com/bpicode/tmus/internal/app/library"
	"github.com/bpicode/tmus/internal/session"
)

func initialBrowserDir(lib *library.Library, startDir, savedDir string) string {
	cwd := cmp.Or(startDir, savedDir)
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if entry, err := lib.EntryFromPath(cwd); err == nil {
		if filesystemPath, ok := entry.FilesystemPath(); ok && filesystemPath == cwd {
			if abs, err := filepath.Abs(cwd); err == nil {
				cwd = abs
			}
			if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
				cwd = resolved
			}
		}
	}
	return cwd
}

// Preferences returns the terminal settings to persist for the next launch.
func (m *Model) Preferences() (session.Browser, session.Lyrics) {
	return session.Browser{Cwd: m.browser.Cwd}, session.Lyrics{FollowLine: m.lyrics.FollowLine()}
}
