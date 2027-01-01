package config

type LyricsConfig struct {
	LrcLib LrcLibConfig `toml:"lrclib"`
}

type LrcLibCacheConfig struct {
	Enabled bool `toml:"enabled" comment:"Enable on-disk cache for lyrics"`
}

type LrcLibConfig struct {
	Enabled bool              `toml:"enabled" comment:"Look up lyrics on lrclib.net when local lyrics are unavailable.\nThis sends the title, artist, album and duration when available.\nIf the title is missing, tmus sends the filename without its extension instead."`
	Cache   LrcLibCacheConfig `toml:"cache"`
}
