package signal

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type target struct {
	kind     domainstep.SignalKind
	patience time.Duration
	err      error
}

func (t *target) Signal(
	_ context.Context,
	kind domainstep.SignalKind,
	patience time.Duration,
) error {
	t.kind, t.patience = kind, patience
	return t.err
}

func TestExecute_SignalsTheProgramItWasGiven(
	t *testing.T,
) {
	refused := errors.New("refused")
	tests := map[string]struct {
		timeout string
		want    target
	}{
		"with a timeout":     {"5s", target{kind: domainstep.SignalKindGraceful, patience: 5 * time.Second}},
		"without one":        {"", target{kind: domainstep.SignalKindGraceful}},
		"that can't be done": {"5s", target{kind: domainstep.SignalKindGraceful, patience: 5 * time.Second, err: refused}},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			got := target{err: tc.want.err}
			step := domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, tc.timeout, true)

			err := NewHandler().Execute(t.Context(), wizstep.Request{Target: &got}, step)

			require.ErrorIs(t, err, tc.want.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestExecute_WhatCannotBeDone_SaysSo(
	t *testing.T,
) {
	stop := domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "5s", true)
	require.ErrorIs(t, NewHandler().Execute(t.Context(), wizstep.Request{}, stop), ErrNoProcess)

	unreadable := domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "soon", true)
	err := NewHandler().Execute(t.Context(), wizstep.Request{Target: &target{}}, unreadable)
	assert.ErrorContains(t, err, `invalid timeout "soon"`)
}
