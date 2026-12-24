package program_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime/internal/program"
)

func TestSignal_OpenedAnewFromTheOneThatIsLeft_ReachesItsSiblingsToo(
	t *testing.T,
) {
	for _, kind := range everyKind {
		t.Run(string(kind), func(
			t *testing.T,
		) {
			f := startSiblings(t)
			going := program.New(f.list, nobodys{}, patiently, f.started())
			require.NotNil(t, left(going))
			f.leave()
			others := left(going)
			require.NotNil(t, others)
			assert.Equal(t, f.parent, others.First)

			again := program.New(f.list, nobodys{}, patiently, *others)
			again.Look()
			assert.Len(t, again.Rest(), 2)
			require.NoError(t, again.Signal(t.Context(), kind))

			require.NoError(t, again.AwaitEnd(t.Context(), patience))
			assert.False(t, slices.ContainsFunc(f.siblings, f.list.IsRunning))
		})
	}
}
