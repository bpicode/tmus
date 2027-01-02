package library

import (
	"cmp"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/bodgit/sevenzip"
)

type sevenZipHandler struct{}

func newSevenZipHandler() archiveHandler {
	return &sevenZipHandler{}
}

func (h *sevenZipHandler) scheme() string {
	return "7z"
}

func (h *sevenZipHandler) isArchivePath(value string) bool {
	if strings.HasPrefix(value, "arch://7z:") {
		return true
	}
	return strings.HasSuffix(strings.ToLower(value), ".7z")
}

func (h *sevenZipHandler) list(value string, showHidden bool) ([]Entry, error) {
	archivePath, inner, err := splitArchivePath(h.scheme(), value)
	if err != nil {
		return nil, err
	}

	reader, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("open 7z: %w", err)
	}
	defer reader.Close()

	dir := cmp.Or(inner, ".")
	entries, err := fs.ReadDir(reader, dir)
	if err != nil {
		return nil, fmt.Errorf("read 7z directory %q: %w", dir, err)
	}

	items := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		items = append(items, archiveEntry{
			name:  name,
			path:  buildArchivePath(h.scheme(), archivePath, path.Join(dir, name)),
			isDir: entry.IsDir(),
		})
	}

	return items, nil
}

func (h *sevenZipHandler) open(value string) (io.ReadCloser, error) {
	archivePath, inner, err := splitArchivePath(h.scheme(), value)
	if err != nil {
		return nil, err
	}
	if inner == "" {
		return nil, fmt.Errorf("7z path missing entry")
	}

	//goland:noinspection GoResourceLeak
	reader, err := sevenzip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("open 7z: %w", err)
	}

	file, err := reader.Open(inner)
	if err != nil {
		_ = reader.Close()
		return nil, fmt.Errorf("open 7z entry %q: %w", inner, err)
	}

	rc := &archiveReadCloser{ReadCloser: file, closer: reader.Close}
	info, err := file.Stat()
	if err != nil {
		_ = rc.Close()
		return nil, fmt.Errorf("stat 7z entry %q: %w", inner, err)
	}
	if info.IsDir() {
		_ = rc.Close()
		return nil, fmt.Errorf("7z entry is a directory: %s", inner)
	}

	return rc, nil
}
