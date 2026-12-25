package removal

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	stopServer      = "stop github.com/acme/server@stable"
	uninstallServer = "uninstall github.com/acme/server@stable"
	withdrawServer  = "withdraw github.com/acme/server@stable"
)

func always(
	context.Context,
) (bool, error) {
	return true, nil
}

func TestRetire(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		state   domain.ArrowState
		refused string
		want    []string
		err     error
	}{
		{"one that is ready", domain.ArrowStateReady, "", []string{uninstallServer}, nil},
		{"one that is leaving", domain.ArrowStateUninstalling, "", nil, nil},
		{"one that runs", domain.ArrowStateRunning, "", []string{stopServer}, apperrors.ErrArrowRunning},
		{"one that is stopping", domain.ArrowStateStopping, "", nil, apperrors.ErrArrowRunning},
		{"one that can't be stopped", domain.ArrowStateRunning, stopServer, []string{stopServer}, assert.AnError},
		{"one whose job can't be withdrawn", domain.ArrowStateReady, withdrawServer, nil, assert.AnError},
		{"one that can't leave", domain.ArrowStateReady, uninstallServer, []string{uninstallServer}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newFamily()
			family.errors[tc.refused] = assert.AnError

			err := family.removal().Retire(t.Context(), server, tc.state, always)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, family.recorded())
		})
	}
}

func TestRetireOnceFree(
	t *testing.T,
) {
	for _, isUnneeded := range []bool{true, false} {
		family := newFamily()
		removing := family.removal()

		look := func(context.Context) (bool, error) { return isUnneeded, nil }
		require.NoError(t, removing.RetireOnceFree(t.Context(), server, look))

		require.NoError(t, removing.Drain(t.Context()))
		assert.Equal(t, isUnneeded, len(family.recorded()) == 1)
	}
}

func TestRetireOnceFree_WaitsForTheTurnAndLooksThen(
	t *testing.T,
) {
	family := newFamily()
	turns := parentturn.New(family, family)
	removing := family.removalInTurn(turns)
	done, _, err := turns.Enter(t.Context(), downloadjob.Job{ID: "u", Namespace: server, Verb: downloadjob.VerbUpdate})
	require.NoError(t, err)
	looked := make(chan struct{})
	isUnneeded := func(context.Context) (bool, error) {
		close(looked)
		return true, nil
	}

	require.ErrorIs(t, removing.RetireOnceFree(t.Context(), server, isUnneeded), apperrors.ErrStateViolation)
	assert.Empty(t, looked)
	assert.Empty(t, family.recorded())
	done()

	<-looked
	require.NoError(t, removing.Drain(t.Context()))
	assert.Equal(t, []string{uninstallServer}, family.recorded())
}

func TestRetireOnceFree_AShutdownComesFirst(
	t *testing.T,
) {
	family := newFamily()
	turns := parentturn.New(family, family)
	removing := family.removalInTurn(turns)
	done, _, err := turns.Enter(t.Context(), downloadjob.Job{ID: "u", Namespace: server, Verb: downloadjob.VerbUpdate})
	require.NoError(t, err)
	defer done()
	needed := func(context.Context) (bool, error) { return true, nil }
	require.ErrorIs(t, removing.RetireOnceFree(t.Context(), server, needed), apperrors.ErrStateViolation)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.Error(t, removing.Drain(ctx))
	require.ErrorIs(t, removing.RetireOnceFree(t.Context(), server, needed), apperrors.ErrInterrupted)

	assert.Empty(t, family.recorded())
}

func TestRetireAtOnce_ABusyFamilyIsAnAnswer(
	t *testing.T,
) {
	family := newFamily()
	turns := parentturn.New(family, family)
	removing := family.removalInTurn(turns)
	done, _, err := turns.Enter(t.Context(), downloadjob.Job{ID: "u", Namespace: server, Verb: downloadjob.VerbUpdate})
	require.NoError(t, err)

	require.ErrorIs(t, removing.RetireAtOnce(t.Context(), server, domain.ArrowStateReady, always), apperrors.ErrStateViolation)
	done()
	require.NoError(t, removing.Drain(t.Context()))
	assert.Empty(t, family.recorded())

	again := family.removalInTurn(turns)
	require.NoError(t, again.RetireAtOnce(t.Context(), server, domain.ArrowStateReady, always))
	assert.Equal(t, []string{uninstallServer}, family.recorded())
}
