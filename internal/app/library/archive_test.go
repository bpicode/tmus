package library

import (
	"io"
	"io/fs"
	"path/filepath"
	"testing"

	_ "github.com/bpicode/tmus/testing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArchiveHandlers(t *testing.T) {
	testArchives := []string{
		"test-archive.zip",
		"test-archive.tar.gz",
		"test-archive.tar.xz",
		"test-archive.7z",
		"test-archive.rar",
	}
	registry := archiveHandlers()

	for _, testArchive := range testArchives {
		t.Run(testArchive, func(t *testing.T) {
			p := filepath.Join("testdata", testArchive)
			h := registry.findHandler(p)
			require.NotNil(t, h)

			l, err := h.list(p, false)
			require.NoError(t, err)
			require.Len(t, l, 1)

			dir := l[0]
			assert.True(t, dir.IsDir())

			l, err = h.list(dir.Path(), false)
			require.NoError(t, err)
			require.Len(t, l, 1)

			file := l[0]
			assert.False(t, file.IsDir())
			reader, err := h.open(file.Path())
			require.NoError(t, err)
			defer reader.Close()
			bytes, err := io.ReadAll(reader)
			require.NoError(t, err)
			assert.Equal(t, "dummy-music-data\n", string(bytes))
		})
	}
}

func TestSevenZipDirectoryWithoutAttributes(t *testing.T) {
	// Both entries lack attributes and data streams. Only empty.mp3 has
	// the EmptyFile flag. Album has no children to imply it's a directory.
	root := archiveBrowsePath(t, filepath.Join("testdata", "no-attributes.7z"))
	entries, err := List(root)
	require.NoError(t, err)
	require.Equal(t, []string{"Album", "empty.mp3"}, entryNames(entries))

	dir, ok := entries[0].BrowsePath()
	require.True(t, ok)
	children, err := List(dir)
	require.NoError(t, err)
	assert.Empty(t, children)

	assert.False(t, entries[1].IsDir())
	source, err := entries[1].Open(t.Context())
	require.NoError(t, err)
	data, err := io.ReadAll(source.Reader)
	assert.NoError(t, source.Reader.Close())
	require.NoError(t, err)
	assert.Empty(t, data)
}

func TestSevenZipDotEntries(t *testing.T) {
	// The archive contains explicit "." and ".." directories at both levels.
	archive := filepath.Join("testdata", "dot-entries.7z")
	h := newSevenZipHandler()
	tests := []struct {
		name       string
		dir        string
		showHidden bool
		want       []string
	}{
		{name: "hide hidden", want: []string{"Album", "a.mp3"}},
		{name: "show hidden", showHidden: true, want: []string{"Album", "a.mp3", ".hidden", ".b.mp3"}},
		{name: "nested", dir: "Album", showHidden: true, want: []string{"c.mp3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entries, err := h.list(buildArchivePath(h.scheme(), archive, tt.dir), tt.showHidden)
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, entryNames(entries))
		})
	}
}

func TestSevenZipMemberPaths(t *testing.T) {
	// The archive stores Album\Disc/song.mp3 and two copies of Dup/a.mp3.
	archive := filepath.Join("testdata", "member-paths.7z")
	root := archiveBrowsePath(t, archive)
	entries, err := List(root)
	require.NoError(t, err)
	require.Equal(t, []string{"Album", "Dup"}, entryNames(entries))

	discs, err := List(entries[0].Path())
	require.NoError(t, err)
	require.Equal(t, []string{"Disc"}, entryNames(discs))
	tracks, err := List(discs[0].Path())
	require.NoError(t, err)
	require.Len(t, tracks, 1)
	assert.Equal(t, "song.mp3", tracks[0].Name())
	assert.Equal(t, buildArchivePath("7z", archive, "Album/Disc/song.mp3"), tracks[0].Path())

	_, err = List(entries[1].Path())
	assert.ErrorContains(t, err, "duplicate")

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "listed track", path: tracks[0].Path(), want: "abcdef"},
		{name: "first duplicate", path: buildArchivePath("7z", archive, "Dup/a.mp3"), want: "first"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry, err := EntryFromPath(tt.path)
			require.NoError(t, err)
			source, err := entry.Open(t.Context())
			require.NoError(t, err)
			data, err := io.ReadAll(source.Reader)
			assert.NoError(t, source.Reader.Close())
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(data))
		})
	}
}

func TestSevenZipInvalidMemberPaths(t *testing.T) {
	archive := filepath.Join("testdata", "member-paths.7z")
	h := newSevenZipHandler()
	// Cleaning any of these paths would silently select the real Album/Disc.
	for _, dir := range []string{"Album/./Disc", "Album/Other/../Disc", "Album//Disc"} {
		t.Run(dir, func(t *testing.T) {
			_, err := h.list(buildArchivePath(h.scheme(), archive, dir), true)
			assert.ErrorIs(t, err, fs.ErrInvalid)

			rc, err := h.open(buildArchivePath(h.scheme(), archive, dir+"/song.mp3"))
			if rc != nil {
				assert.NoError(t, rc.Close())
			}
			assert.ErrorIs(t, err, fs.ErrInvalid)
		})
	}
}

func TestSevenZipOpenErrors(t *testing.T) {
	archive := filepath.Join("testdata", "member-paths.7z")
	lib := New(Options{MaxArchiveMemberBytes: 5})

	_, err := lib.openArchiveEntry(buildArchivePath("7z", archive, "Album"))
	assert.ErrorContains(t, err, "directory")

	_, err = lib.openArchiveEntry(buildArchivePath("7z", archive, "missing.mp3"))
	assert.ErrorIs(t, err, fs.ErrNotExist)

	rc, err := lib.openArchiveEntry(buildArchivePath("7z", archive, "Album/Disc/song.mp3"))
	require.NoError(t, err)
	_, err = io.ReadAll(rc)
	assert.NoError(t, rc.Close())
	assert.ErrorIs(t, err, ErrArchiveMemberTooLarge)
}
