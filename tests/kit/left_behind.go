//go:build integration

package kit

import (
	"fmt"
	"strings"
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
	method string,
	timeout time.Duration,
) int {
	t.Helper()
	WaitForOutput(t, tc, ns, method, " of ", timeout)
	left := PrintedAsLeft(t, tc, ns, method)
	WaitForRuntime(t, tc, ns, "the program left behind", timeout, func(
		rt dto.ArrowRuntimeDTO,
	) bool {
		return rt.ActiveRun != nil && rt.ActiveRun.PID == left
	})
	return left
}

func PrintedAsLeft(
	t *testing.T,
	tc *TypedClient,
	ns string,
	method string,
) int {
	t.Helper()
	printed, _ := tc.Output(ns, method)
	var left, group int
	_, err := fmt.Sscanf(printed.Text[strings.Index(printed.Text, "left "):], leftLine, &left, &group)
	require.NoError(t, err)
	t.Cleanup(func() { KillGroup(group) })
	return left
}
