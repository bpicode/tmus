package config

// MPRISConfig holds DBus/MPRIS integration settings.
type MPRISConfig struct {
	Enabled bool `toml:"enabled" comment:"Enable DBus/MPRIS integration for media controls."`
}
