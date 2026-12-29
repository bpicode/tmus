package library

import (
	"fmt"
	"path/filepath"
	"strings"
)

// AbsolutePath resolves local paths and archive filenames against the working directory.
// Other URIs and empty paths are returned as supplied.
func AbsolutePath(value string) string {
	if isArchivePath(value) {
		scheme, archivePath, _, err := splitArchiveURI(value)
		if err != nil {
			return value
		}
		prefix := "arch://" + scheme + ":"
		memberSuffix := value[len(prefix)+len(archivePath):]
		return prefix + absoluteLocalPath(archivePath) + memberSuffix
	}
	if value == "" || strings.Contains(value, "://") {
		return value
	}
	return absoluteLocalPath(value)
}

func absoluteLocalPath(value string) string {
	path := filepath.Clean(value)
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func splitArchivePath(scheme, value string) (archivePath, inner string, err error) {
	if trimmed, ok := strings.CutPrefix(value, fmt.Sprintf("arch://%s:", scheme)); ok {
		archivePath, inner, _ = strings.Cut(trimmed, "::")
		inner = strings.TrimPrefix(inner, "/")
		if archivePath == "" {
			return "", "", fmt.Errorf("archive path missing")
		}
		return archivePath, inner, nil
	}

	archivePath = value
	inner = ""
	return archivePath, inner, nil
}

func isArchivePath(value string) bool {
	return strings.HasPrefix(value, "arch://")
}

func splitArchiveURI(value string) (scheme, archivePath, inner string, err error) {
	trimmed, ok := strings.CutPrefix(value, "arch://")
	if !ok {
		return "", "", "", fmt.Errorf("not an archive path")
	}
	scheme, _, ok = strings.Cut(trimmed, ":")
	if !ok || scheme == "" {
		return "", "", "", fmt.Errorf("invalid archive path")
	}
	archivePath, inner, err = splitArchivePath(scheme, value)
	return scheme, archivePath, inner, err
}

func buildArchivePath(scheme, archivePath, inner string) string {
	archivePath = filepath.Clean(archivePath)
	if inner == "" {
		return fmt.Sprintf("arch://%s:%s", scheme, archivePath)
	}
	return fmt.Sprintf("arch://%s:%s::%s", scheme, archivePath, inner)
}

func entryExt(value string) string {
	trimmed, ok := strings.CutPrefix(value, "arch://")
	if !ok {
		return ""
	}
	_, inner, ok := strings.Cut(trimmed, "::")
	if !ok {
		return ""
	}
	inner = strings.TrimPrefix(inner, "/")
	if inner == "" {
		return ""
	}
	return filepath.Ext(inner)
}
