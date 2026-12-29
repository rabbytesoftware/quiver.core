//go:build !windows

package process

import (
	"testing"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func unmovedButForItsConsole(
	t *testing.T,
) (Open, func(
	process domainRuntime.Process,
),
) {
	t.Helper()
	return open, unmoved(t)
}
