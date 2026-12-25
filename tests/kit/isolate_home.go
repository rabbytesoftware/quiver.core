//go:build integration

package kit

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/rabbytesoftware/quiver.core/internal/core/config"
)

const (
	quiverHomeEnv  = "QUIVER_HOME"
	forwardingOff  = "config:\n  netbridge:\n    enabled: false\n"
	configFileName = "config.yaml"
)

var errForwardingOn = errors.New("tests would open ports on the real router")

func isolateHome() (func(), error) {
	dir, err := os.MkdirTemp("", "qv-kit-home-*")
	if err != nil {
		return nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	err = os.WriteFile(filepath.Join(dir, configFileName), []byte(forwardingOff), 0o600)
	if err != nil {
		cleanup()
		return nil, err
	}
	err = os.Setenv(quiverHomeEnv, dir)
	if err != nil {
		cleanup()
		return nil, err
	}
	if config.GetNetbridge().Enabled {
		cleanup()
		return nil, errForwardingOn
	}
	return cleanup, nil
}
