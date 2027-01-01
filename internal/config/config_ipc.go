package config

import "fmt"

// IPCConfig holds single-instance IPC settings.
type IPCConfig struct {
	SingleInstance SingleInstanceMode `toml:"single_instance" comment:"Single-instance handoff method: auto, unix-socket, or off."`
}

// Validate ensures the configured IPC mode is recognized.
func (c IPCConfig) Validate() error {
	switch c.SingleInstance {
	case SingleInstanceAuto, SingleInstanceUnixSocket, SingleInstanceOff:
		return nil
	default:
		return fmt.Errorf("ipc.single_instance must be one of auto, unix-socket, off")
	}
}

// SingleInstanceMode selects the IPC method used for single-instance handoff.
type SingleInstanceMode string

// SingleInstanceAuto uses the platform's preferred supported IPC method.
const (
	SingleInstanceAuto SingleInstanceMode = "auto"
	// SingleInstanceUnixSocket explicitly requires Unix-socket IPC.
	SingleInstanceUnixSocket SingleInstanceMode = "unix-socket"
	// SingleInstanceOff disables single-instance IPC handoff.
	SingleInstanceOff SingleInstanceMode = "off"
)
