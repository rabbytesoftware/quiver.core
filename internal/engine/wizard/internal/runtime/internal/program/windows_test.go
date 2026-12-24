//go:build windows

package program_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestSignal_EveryKindEndsTheProgram(
	t *testing.T,
) {
	for _, kind := range []domainstep.SignalKind{
		domainstep.SignalKindGraceful, domainstep.SignalKindInterrupt, domainstep.SignalKindKill,
	} {
		t.Run(string(kind), func(
			t *testing.T,
		) {
			f := startFamily(t)

			require.NoError(t, f.open(f.parent).Signal(t.Context(), kind))

			f.requireAllGone(t)
		})
	}
}
