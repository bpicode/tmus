package config

import "fmt"

// LibraryConfig holds media library settings.
type LibraryConfig struct {
	MaxArchiveMemberSize ByteSize `toml:"max_archive_member_size" comment:"Maximum decoded size of one file inside an archive. Decompression may use additional memory."`
}

// Validate ensures library settings are sane.
func (c LibraryConfig) Validate() error {
	if c.MaxArchiveMemberSize <= 0 {
		return fmt.Errorf("library.max_archive_member_size must be > 0")
	}
	return nil
}
