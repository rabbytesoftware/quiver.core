package bracket

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type gate struct {
	needsErr error
	heldErr  error
	inside   int
}

func (g *gate) EnterNeeds(
	string,
	...*domain.Arrow,
) (leave func(), err error) {
	if g.needsErr != nil {
		return nil, g.needsErr
	}
	g.inside++
	return func() { g.inside-- }, nil
}

func (g *gate) RefuseHeld(
	context.Context,
	string,
	[]domain.Namespace,
) error {
	return g.heldErr
}

func (g *gate) whileInside(
	t *testing.T,
	answer error,
) func(
	context.Context,
	domain.Namespace,
) error {
	return func(context.Context, domain.Namespace) error {
		assert.Equal(t, 1, g.inside)
		return answer
	}
}

func guardedBy(
	f *bracketFixture,
	names *gate,
) *harness {
	uc := f.usecase()
	uc.updater.(*updater).entrance = names
	return uc
}

func TestUpdate_WhatItWouldNeedIsHeld_IsRefused(
	t *testing.T,
) {
	for name, names := range map[string]*gate{
		"at the request":     {heldErr: apperrors.ErrStateViolation},
		"when its turn came": {needsErr: apperrors.ErrStateViolation},
	} {
		t.Run(name, func(t *testing.T) {
			target := rollingTarget()
			f := newBracketFixture(domain.ArrowStateReady, &target)

			err := guardedBy(f, names).Execute(t.Context(), rollingRow, domain.MethodUpdate, nil)

			require.ErrorIs(t, err, apperrors.ErrStateViolation)
			assert.NotContains(t, f.log.all(), "stage c2")
		})
	}
}

func TestUpdate_ItsNeedsAreEnteredUntilItIsOver(
	t *testing.T,
) {
	for name, stageErr := range map[string]error{"it goes well": nil, "it fails": assert.AnError} {
		t.Run(name, func(t *testing.T) {
			target := rollingTarget()
			f := newBracketFixture(domain.ArrowStateReady, &target)
			names := &gate{}
			f.runtime.SettlePortsFn = names.whileInside(t, stageErr)

			err := guardedBy(f, names).Execute(t.Context(), rollingRow, domain.MethodUpdate, nil)

			require.ErrorIs(t, err, stageErr)
			assert.Zero(t, names.inside)
		})
	}
}

func TestUpdate_WhatIsInstalledCannotBeRead(
	t *testing.T,
) {
	target := rollingTarget()
	f := newBracketFixture(domain.ArrowStateReady, &target)
	f.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }
	uc := f.usecase()

	_, _, planErr := uc.updater.PlanUpdate(t.Context(), rollingRow, nil)
	carryErr := uc.updater.CarryOut(t.Context(), updateJob(rollingRow, target, nil))

	require.ErrorIs(t, planErr, assert.AnError)
	assert.ErrorIs(t, carryErr, assert.AnError)
}
