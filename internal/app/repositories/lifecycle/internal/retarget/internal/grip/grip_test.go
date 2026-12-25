package grip_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/grip"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	stable  = domain.Namespace("github.com/user/app@stable")
	nightly = domain.Namespace("github.com/user/app@nightly")
)

type names struct {
	taken      []domain.Namespace
	lent       []domain.Namespace
	refused    domain.Namespace
	beside     domain.Namespace
	reclaimed  []domain.Namespace
	reclaimErr error
}

func (n *names) Take(
	_ context.Context,
	asked ...domain.Namespace,
) (letGo func(), err error) {
	if slices.Contains(asked, n.refused) {
		return nil, assert.AnError
	}
	n.taken = append(n.taken, asked...)
	return func() { n.taken, n.lent = nil, nil }, nil
}

func (n *names) Lend(
	ns domain.Namespace,
	beside domain.Namespace,
) {
	n.lent = append(n.lent, ns)
	n.beside = beside
}

func (n *names) Reclaim(
	_ context.Context,
	names ...domain.Namespace,
) error {
	n.reclaimed = names
	if n.reclaimErr == nil {
		n.lent = nil
	}
	return n.reclaimErr
}

func job() downloadjob.Job {
	return downloadjob.Job{ID: "a", Namespace: stable, SwitchTo: nightly}
}

func TestGrip_TakesTheNamesOfAJobOnce(
	t *testing.T,
) {
	taken := &names{}
	held := grip.New(taken)

	require.NoError(t, held.Take(t.Context(), job()))
	require.NoError(t, held.Take(t.Context(), job()))
	assert.ElementsMatch(t, []domain.Namespace{stable, nightly}, taken.taken)

	held.Release("a")
	held.Release("a")
	assert.Empty(t, taken.taken)
}

func TestLend_TheOldNameUntilItIsTakenAgain(
	t *testing.T,
) {
	taken := &names{}
	held := grip.New(taken)
	held.Lend(job())
	assert.Empty(t, taken.lent)
	require.NoError(t, held.Take(t.Context(), job()))

	held.Lend(job())
	assert.Equal(t, []domain.Namespace{stable}, taken.lent)
	assert.Equal(t, nightly, taken.beside)

	taken.reclaimErr = assert.AnError
	require.ErrorIs(t, held.Take(t.Context(), job()), assert.AnError)
	taken.reclaimErr = nil
	require.NoError(t, held.Take(t.Context(), job()))
	assert.Empty(t, taken.lent)
	assert.Equal(t, []domain.Namespace{stable, nightly}, taken.reclaimed)
	assert.Equal(t, []domain.Namespace{stable, nightly}, taken.taken)

	held.Lend(job())
	held.Release("a")
	assert.Empty(t, taken.taken)
}

func TestTake_OneNameThatIsRefused_LeavesNone(
	t *testing.T,
) {
	for _, refused := range []domain.Namespace{stable, nightly} {
		taken := &names{refused: refused}

		require.ErrorIs(t, grip.New(taken).Take(t.Context(), job()), assert.AnError)

		assert.Empty(t, taken.taken)
	}
}
