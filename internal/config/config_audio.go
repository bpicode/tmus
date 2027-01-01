package config

import "fmt"

// AudioConfig holds audio-related settings.
type AudioConfig struct {
	SampleRate      int `toml:"sample_rate" comment:"Output sample rate in Hz. 44100 is a safe default."`
	ResampleQuality int `toml:"resample_quality" comment:"Resample quality 1-64 used only when source sample rate differs from output. 1-2: very fast/low quality; 3-4: good balance; >6: offline/CPU-heavy. Sane values are usually <16."`
	BufferMs        int `toml:"buffer_ms" comment:"Speaker buffer size in milliseconds (lower = lower latency, higher = more stable)."`
}

// Validate ensures audio settings are sane.
func (c AudioConfig) Validate() error {
	if c.SampleRate <= 0 {
		return fmt.Errorf("audio.sample_rate must be > 0")
	}
	if c.ResampleQuality < 1 || c.ResampleQuality > 64 {
		return fmt.Errorf("audio.resample_quality must be between 1 and 64")
	}
	if c.BufferMs <= 0 {
		return fmt.Errorf("audio.buffer_ms must be > 0")
	}
	return nil
}
