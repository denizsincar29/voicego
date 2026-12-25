//go:build windows

package lint

import (
	"fmt"
	"log/slog"
	"net"
	"voicego/internal/config"
)

// Windows has no systemd socket activation. This port uses TCP SSIP only.
type socketActivation struct{}

func prepareSocketActivation(root config.Root, logger *slog.Logger) (*socketActivation, error) {
	if root.Transports.Unix.Enabled {
		return nil, fmt.Errorf("Windows preview: set transports.unix.enabled=false and enable transports.tcp")
	}
	return nil, nil
}
func (a *socketActivation) claim(logger *slog.Logger) (*net.UnixListener, error) {
	return nil, fmt.Errorf("systemd socket activation is unavailable on Windows")
}
func closeActivationFDs(a *socketActivation, logger *slog.Logger) {}
