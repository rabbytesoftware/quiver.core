package claim_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/claim"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

const (
	nightly = domain.Namespace("github.com/user/app@nightly")
	java    = domain.Namespace("github.com/user/java@v21")
)

type names struct {
	failing map[string]error
	calls   []string
}

func (n *names) call(
	what string,
) (leave func(), err error) {
	n.calls = append(n.calls, what)
	return func() { n.calls = append(n.calls, "leave "+what) }, n.failing[what]
}

func (n *names) EnterName(
	op string,
	ns domain.Namespace,
) (leave func(), err error) {
	return n.call(op + " " + ns.Ref())
}

func (n *names) EnterNeeds(
	op string,
	arrows ...*domain.Arrow,
) (leave func(), err error) {
	return n.call(op + " needs of " + arrows[0].Namespace.Ref())
}

func (n *names) RefuseHeld(
	_ context.Context,
	op string,
	_ []domain.Namespace,
) error {
	_, err := n.call(op + " added")
	return err
}

func (n *names) Add(
	[]domain.Namespace,
) (drop func()) {
	drop, _ = n.call("cover")
	return drop
}

func TestRefuseHeld(
	t *testing.T,
) {
	all := []string{"switch nightly", "switch added", "leave switch nightly"}
	tests := []struct {
		name    string
		failing map[string]error
		calls   []string
		want    error
	}{
		{"all is free", nil, all, nil},
		{"the new name is held", map[string]error{"switch nightly": assert.AnError}, all[:1], assert.AnError},
		{"what it adds is held", map[string]error{"switch added": assert.AnError}, all, assert.AnError},
		{"what it adds needs itself", map[string]error{"switch added": deptree.ErrCyclicDependency}, all, apperrors.ErrInvalidManifest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := &names{failing: tt.failing}

			err := claim.New(n, n).RefuseHeld(t.Context(), nightly, []domain.Namespace{java})

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, tt.calls, n.calls)
		})
	}
}

func TestEnterSteps_CoversWhatItAddsUntilItLeaves(
	t *testing.T,
) {
	n := &names{}

	leave, err := claim.New(n, n).EnterSteps(&domain.Arrow{Namespace: nightly}, []domain.Namespace{java})
	require.NoError(t, err)
	assert.Equal(t, []string{"switch needs of nightly", "cover"}, n.calls)
	leave()

	assert.Equal(t, []string{"leave cover", "leave switch needs of nightly"}, n.calls[2:])
}

func TestEnterSteps_WhatItNeedsIsHeld_CoversNothing(
	t *testing.T,
) {
	n := &names{failing: map[string]error{"switch needs of nightly": assert.AnError}}

	_, err := claim.New(n, n).EnterSteps(&domain.Arrow{Namespace: nightly}, nil)

	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []string{"switch needs of nightly"}, n.calls)
}
