package bracket

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestCarryOut_KeepsTheTurnUntilTheUpdateIsSettled(
	t *testing.T,
) {
	const server = domain.Namespace("github.com/acme/server")
	testCases := []struct {
		name    string
		extends *domain.Extends
		parent  domain.Namespace
	}{
		{"of the arrow itself", nil, rollingRow},
		{"of the arrow it extends", &domain.Extends{Arrow: server, Type: "map"}, server},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { checkTurnOfAnUpdate(t, tc.extends, tc.parent) })
	}
}

func checkTurnOfAnUpdate(
	t *testing.T,
	extends *domain.Extends,
	parent domain.Namespace,
) {
	f, began := availableFixture(domain.ArrowStateReady), make(chan struct{})
	f.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, Extends: extends}, nil
	}
	f.runtime.BeginUpdateFn = func(context.Context, domainRuntime.RunOrder) error {
		close(began)
		return nil
	}
	uc, ended, settled := f.usecase(), make(chan error, 1), make(chan bool, 1)
	go func() { ended <- uc.updater.CarryOut(t.Context(), updateJob(rollingRow, rollingTarget(), nil)) }()
	<-began
	gone, leave := context.WithCancel(t.Context())
	leave()
	_, held := uc.turns.Take(gone, parent)
	require.ErrorIs(t, held, context.Canceled)
	go func() {
		done, err := uc.turns.Take(t.Context(), parent)
		assert.NoError(t, err)
		settled <- uc.Settling(rollingRow)
		done()
	}()

	uc.onUpdateEnded(t.Context(), updateEnded(rollingRow, domainRuntime.ExecutionOutcomeFailed))

	assert.False(t, <-settled)
	assert.Error(t, <-ended)
}

func TestUpdater_WaitsForTheTurnBeforeItChangesAnything(
	t *testing.T,
) {
	job := updateJob(rollingRow, rollingTarget(), nil)
	testCases := map[string]func(ctx context.Context, updater Updater) error{
		"an update":              func(ctx context.Context, updater Updater) error { return updater.CarryOut(ctx, job) },
		"what a run has built":   func(ctx context.Context, updater Updater) error { return updater.Record(ctx, job) },
		"a run that was cut off": func(ctx context.Context, updater Updater) error { return updater.Restore(ctx, job) },
	}
	for name, change := range testCases {
		t.Run(name, func(t *testing.T) {
			f := availableFixture(domain.ArrowStateReady)
			uc := f.usecase()
			done, err := uc.turns.Take(t.Context(), rollingRow)
			require.NoError(t, err)
			defer done()
			gone, leave := context.WithCancel(t.Context())
			leave()

			require.ErrorIs(t, change(gone, uc.updater), context.Canceled)

			assert.Empty(t, f.log.all())
		})
	}
}

func TestUpdater_ARowThatCannotBeReadHasNoTurn(
	t *testing.T,
) {
	f := availableFixture(domain.ArrowStateReady)
	f.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }
	uc, job := f.usecase(), updateJob(rollingRow, rollingTarget(), nil)

	require.ErrorIs(t, uc.updater.CarryOut(t.Context(), job), assert.AnError)
	require.ErrorIs(t, uc.updater.Record(t.Context(), job), assert.AnError)
	assert.ErrorIs(t, uc.updater.Restore(t.Context(), job), assert.AnError)
}
