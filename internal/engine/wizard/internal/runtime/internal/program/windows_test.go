//go:build windows

package program

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestAppendNew_KnownOnes_AreNotRepeated(
	t *testing.T,
) {
	one, two := domainRuntime.ProcessID{PID: 1, Birth: "1"}, domainRuntime.ProcessID{PID: 2, Birth: "1"}
	later := domainRuntime.ProcessID{PID: 1, Birth: "2"}

	got := appendNew([]domainRuntime.ProcessID{one}, []domainRuntime.ProcessID{one, two, later})

	assert.Equal(t, []domainRuntime.ProcessID{one, two, later}, got)
}
