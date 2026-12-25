//go:build windows

package program

import (
	"context"
	"testing"
	"time"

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

func (nobodyRuns) BeganAt(
	int,
) (time.Time, error) {
	return time.Time{}, proclist.ErrNotRunning
}

func (n nobodyRuns) TakenSince(
	pid int,
) (time.Time, error) {
	return n.BeganAt(pid)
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

func (nobodyRuns) Successors(
	domainRuntime.Process,
) ([]domainRuntime.ProcessID, error) {
	return nil, nil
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
	var looked [][]domainRuntime.ProcessID
	look := func(
		known []domainRuntime.ProcessID,
	) {
		looked = append(looked, known)
	}
	tr := newTree(list, look, func() []domainRuntime.ProcessID { return list.family })
	defer tr.release()

	require.NoError(t, tr.end(t.Context(), []domainRuntime.ProcessID{parent}))

	assert.Len(t, tr.held, 2)
	require.Len(t, looked, 2)
	assert.Equal(t, []domainRuntime.ProcessID{parent}, looked[0])
	assert.ElementsMatch(t, []domainRuntime.ProcessID{parent, child}, looked[1])
}
