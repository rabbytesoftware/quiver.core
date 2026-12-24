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
			require.NotNil(t, going.Left())
			f.leave()
			left := going.Left()
			require.NotNil(t, left)
			assert.Equal(t, f.parent, left.First)

			again := program.New(f.list, nobodys{}, patiently, *left)
			assert.Len(t, again.Rest(), 2)
			require.NoError(t, again.Signal(kind))

			require.NoError(t, again.AwaitEnd(t.Context(), patience))
			assert.False(t, slices.ContainsFunc(f.siblings, f.list.IsRunning))
		})
	}
}
