//go:build integration

package kit

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	dto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
)

const leftLine = "left %d of %d\n"

func WaitForLeft(
	t *testing.T,
	tc *TypedClient,
	ns string,
	said *Voice,
	timeout time.Duration,
) int {
	t.Helper()
	left := SaidAsLeft(t, tc, ns, said, timeout)
	WaitForRuntime(t, tc, ns, "the program left behind", timeout, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		return rt.ActiveRun != nil && rt.ActiveRun.PID == left
	})
	return left
}

func SaidAsLeft(
	t *testing.T,
	tc *TypedClient,
	ns string,
	said *Voice,
	timeout time.Duration,
) int {
	t.Helper()
	var left, group int
	_, err := fmt.Sscanf(said.Said(t, tc, ns, timeout), leftLine, &left, &group)
	require.NoError(t, err)
	t.Cleanup(func() { KillGroup(group) })
	return left
}
