//go:build windows

package program

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/proclist"
)

type nobodyRuns struct {
	family []domainRuntime.ProcessID
}

func (nobodyRuns) List(
	context.Context,
) ([]proclist.Entry, error) {
	return nil, nil
}

func (nobodyRuns) Identify(
	int,
) (domainRuntime.ProcessID, error) {
	return domainRuntime.ProcessID{}, nil
}

func (nobodyRuns) IsRunning(
	domainRuntime.ProcessID,
) bool {
	return false
}

func (nobodyRuns) Describe(
	[]domainRuntime.ProcessID,
) []proclist.Entry {
	return nil
}

func (n nobodyRuns) Family(
	domainRuntime.Process,
	[]domainRuntime.ProcessID,
) ([]domainRuntime.ProcessID, error) {
	return n.family, nil
}

func TestEnd_OnesThatAreGone_AreEachVisitedOnce(
	t *testing.T,
) {
	parent, child := domainRuntime.ProcessID{PID: 1 << 30, Birth: "1"}, domainRuntime.ProcessID{PID: 1<<30 + 4, Birth: "1"}
	list := nobodyRuns{family: []domainRuntime.ProcessID{parent, child}}
	tr := newTree(list, func([]domainRuntime.ProcessID) []domainRuntime.ProcessID { return list.family })
	defer tr.release()

	require.NoError(t, tr.end(t.Context(), []domainRuntime.ProcessID{parent}))

	assert.Len(t, tr.held, 2)
}
