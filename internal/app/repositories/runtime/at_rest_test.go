package runtime_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestIsAtRest(
	t *testing.T,
) {
	run := &domainRuntime.Execution{ID: "run"}
	testCases := []struct {
		name string
		row  domainRuntime.ArrowRuntime
		want bool
	}{
		{"ready", domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, true},
		{"outdated", domainRuntime.ArrowRuntime{State: domain.ArrowStateOutdated}, true},
		{"nothing installed", domainRuntime.ArrowRuntime{State: domain.ArrowStateAbsent}, true},
		{"running", domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning, Execution: run}, false},
		{"left running", domainRuntime.ArrowRuntime{State: domain.ArrowStateDetached}, false},
		{"a method beside it", domainRuntime.ArrowRuntime{State: domain.ArrowStateReady, SideRun: run}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := newTestAsynxRuntime(t)
			repo := newRepoWithAssembler(t, ax, successAssembler())
			none, err := repo.IsAtRest(t.Context(), testNs())
			require.NoError(t, err)
			tc.row.Ref = testNs()
			writeRow(t, ax, tc.row)

			got, err := repo.IsAtRest(t.Context(), testNs())

			require.NoError(t, err)
			assert.True(t, none)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAwaitRest_EndsWithTheAppAndNotEarlier(
	t *testing.T,
) {
	running := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateRunning, Execution: &domainRuntime.Execution{ID: "app"}}
	over := domainRuntime.ArrowRuntime{Ref: testNs(), State: domain.ArrowStateReady}
	rows := &hookedRows{Asynx: newTestAsynxRuntime(t)}
	writeRow(t, rows.Asynx, running)
	reads := 0
	rows.onRead = func() {
		reads++
		if reads == 1 {
			writeRow(t, rows.Asynx, over)
		}
	}

	require.NoError(t, notWatched(t, rows, nil).AwaitRest(t.Context(), testNs()))

	assert.Equal(t, 2, reads)
}

func TestAwaitRest_CannotBeRead(
	t *testing.T,
) {
	rows := &hookedRows{Asynx: newTestAsynxRuntime(t), readErr: assert.AnError, onRead: func() {}}

	assert.ErrorIs(t, notWatched(t, rows, nil).AwaitRest(context.WithoutCancel(t.Context()), testNs()), assert.AnError)
}
