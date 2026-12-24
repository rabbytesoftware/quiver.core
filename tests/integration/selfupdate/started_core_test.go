//go:build integration

package selfupdate_test

import (
	"time"

	"github.com/rabbytesoftware/quiver.core/tests/kit"
)

type startedCore struct {
	*kit.Env
}

func (startedCore) PID() int {
	return 0
}

func (c startedCore) End(
	time.Duration,
) {
	c.CloseCrashing()
}
