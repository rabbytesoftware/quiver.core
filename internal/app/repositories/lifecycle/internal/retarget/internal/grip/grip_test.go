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
	taken   []domain.Namespace
	refused domain.Namespace
}

func (n *names) Take(
	_ context.Context,
	asked ...domain.Namespace,
) (letGo func(), err error) {
	if slices.Contains(asked, n.refused) {
		return nil, assert.AnError
	}
	n.taken = append(n.taken, asked...)
	return func() {
		n.taken = slices.DeleteFunc(n.taken, func(ns domain.Namespace) bool { return slices.Contains(asked, ns) })
	}, nil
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

func TestLend_GivesTheOldNameBackUntilItIsTakenAgain(
	t *testing.T,
) {
	taken := &names{}
	held := grip.New(taken)
	held.Lend("a")
	require.NoError(t, held.Take(t.Context(), job()))

	held.Lend("a")
	held.Lend("a")
	assert.Equal(t, []domain.Namespace{nightly}, taken.taken)

	require.NoError(t, held.Take(t.Context(), job()))
	assert.ElementsMatch(t, []domain.Namespace{stable, nightly}, taken.taken)
	held.Lend("a")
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
