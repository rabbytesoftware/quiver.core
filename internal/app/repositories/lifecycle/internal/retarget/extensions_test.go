package retarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func (w *world) RequireAccepted(
	context.Context,
	domain.Namespace,
	*domain.Arrow,
) error {
	return w.failing["accepted"]
}

func (w *world) RequireNoneStranded(
	context.Context,
	domain.Namespace,
	*domain.Arrow,
) error {
	return w.failing["stranded"]
}

func (w *world) RenameLinked(
	_ context.Context,
	from domain.Namespace,
	to domain.Namespace,
) error {
	return w.call("links of " + from.Ref() + " to " + to.Ref())
}

func TestSwitch_AVersionThatDoesNotFitItsFamily_ChangesNothing(
	t *testing.T,
) {
	for _, judged := range []string{"accepted", "stranded"} {
		t.Run(judged, func(t *testing.T) {
			w := newWorld()
			w.failing[judged] = apperrors.ErrExtensionNotAccepted

			_, _, planErr := w.retarget().Plan(t.Context(), switchJob())
			carryErr := w.retarget().CarryOut(t.Context(), switchJob())

			require.ErrorIs(t, planErr, apperrors.ErrExtensionNotAccepted)
			require.ErrorIs(t, carryErr, apperrors.ErrExtensionNotAccepted)
			assert.Equal(t, []string{"look for apps", "badge stable"}, w.calls)
			assert.Equal(t, map[domain.Namespace]*domain.Arrow{stable: {Namespace: stable, UserInstalled: true}}, w.rows)
		})
	}
}
