package retarget

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func (w *world) Add(
	names []domain.Namespace,
) (drop func()) {
	w.needed = names
	return func() { w.needed = nil }
}

type takenNames struct {
	taken  []domain.Namespace
	lent   []domain.Namespace
	err    error
	onTake func()
}

func (n *takenNames) Take(
	ctx context.Context,
	names ...domain.Namespace,
) (letGo func(), err error) {
	if n.err != nil {
		return nil, n.err
	}
	if n.onTake != nil {
		n.onTake()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	n.taken = append(n.taken, names...)
	return func() {
		n.taken = slices.DeleteFunc(n.taken, func(ns domain.Namespace) bool { return slices.Contains(names, ns) })
	}, nil
}

func (n *takenNames) Lend(
	ns domain.Namespace,
	_ domain.Namespace,
) {
	n.lent = append(n.lent, ns)
}

func (n *takenNames) Reclaim(
	context.Context,
	...domain.Namespace,
) error {
	n.lent = nil
	return n.err
}

func (n *takenNames) areFree() bool {
	return len(n.taken) == 0
}

func (n *takenNames) holds(
	ns domain.Namespace,
) bool {
	return slices.Contains(n.taken, ns) && !slices.Contains(n.lent, ns)
}

func (w *world) enterAll(
	names []domain.Namespace,
) (leave func(), err error) {
	if slices.ContainsFunc(names, func(ns domain.Namespace) bool { return slices.Contains(w.held, ns) }) {
		return nil, apperrors.ErrStateViolation
	}
	w.entered++
	return func() { w.entered-- }, nil
}

func (w *world) EnterName(
	_ string,
	ns domain.Namespace,
) (leave func(), err error) {
	return w.enterAll([]domain.Namespace{ns})
}

func (w *world) EnterNeeds(
	string,
	...*domain.Arrow,
) (leave func(), err error) {
	return w.enterAll(w.added)
}

func (w *world) RefuseHeld(
	_ context.Context,
	_ string,
	names []domain.Namespace,
) error {
	leave, err := w.enterAll(names)
	if err != nil {
		return err
	}
	leave()
	return nil
}

func TestPlan_WhatAnotherSwitchHolds_IsRefused(
	t *testing.T,
) {
	for name, held := range map[string]domain.Namespace{"the version it goes to": nightly, "what that one adds": java} {
		t.Run(name, func(t *testing.T) {
			w := droppingRedis()
			w.held = []domain.Namespace{held}

			_, _, err := w.retarget().Plan(t.Context(), switchJob())

			require.ErrorIs(t, err, apperrors.ErrStateViolation)
			assert.Empty(t, w.calls)
		})
	}
}

func TestCarryOut_WhatItAddsIsHeldByNow_ChangesNothing(
	t *testing.T,
) {
	w := droppingRedis()
	w.held = []domain.Namespace{java}

	err := w.retarget().CarryOut(t.Context(), switchJob())

	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.NotContains(t, w.calls, "install added")
	assert.Zero(t, w.entered)
}

func TestCarryOut_ItsNeedsAreEnteredWhileItsStepsRun(
	t *testing.T,
) {
	w := droppingRedis()
	entered := map[string]int{}
	w.onCall = func(call string) { entered[call] = w.entered }

	require.NoError(t, w.retarget().CarryOut(t.Context(), switchJob()))

	assert.Equal(t, 1, entered["install added"])
	assert.Equal(t, 1, entered["run"])
	assert.Zero(t, w.entered)
}

func TestRename_TheNewVersionNeedsWhatIsHeld_IsRefused(
	t *testing.T,
) {
	w := newWorld()
	w.runtimes = map[domain.Namespace]*domainRuntime.ArrowRuntime{}
	r := w.retarget()
	job, _, err := r.Plan(t.Context(), switchJob())
	require.NoError(t, err)
	w.added, w.held = []domain.Namespace{java}, []domain.Namespace{java}

	require.ErrorIs(t, r.Rename(t.Context(), job), apperrors.ErrStateViolation)

	assert.Equal(t, map[domain.Namespace]string{stable: "saves"}, w.folders)
	assert.True(t, w.names.areFree())
}

func TestHold_ASwitchThatWaitsForItsApp_LendsTheOldName(
	t *testing.T,
) {
	for name, waitsFor := range map[string]domain.Namespace{"it waits": stable, "it doesn't": ""} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			job := switchJob()
			job.WaitingFor = waitsFor

			require.NoError(t, w.retarget().Hold(t.Context(), job))

			assert.Equal(t, waitsFor == "", w.names.holds(stable))
			assert.True(t, w.names.holds(nightly))
		})
	}
}
