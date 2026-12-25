package entrance_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	app    = domain.Namespace("github.com/user/app@stable")
	tool   = domain.Namespace("github.com/user/tool@v1")
	needy  = domain.Namespace("github.com/user/needy@v1")
	single = domain.Namespace("github.com/user/single@v1")
)

func enteredOver(
	t *testing.T,
	graph *mocks.MockGraph,
) (entrance.Entrance, hold.Hold) {
	t.Helper()
	names := hold.New()
	_, err := names.Take(t.Context(), app)
	require.NoError(t, err)
	names.Lend(app, tool.WithRef("v9"))
	return entrance.New(names, graph), names
}

func TestEntrance_WhileTheAppOfASwitchIsOpen(
	t *testing.T,
) {
	entered, _ := enteredOver(t, &mocks.MockGraph{})

	_, err := entered.EnterName("add", app)
	require.ErrorIs(t, err, apperrors.ErrStateViolation)

	leave, err := entered.UseName("stop", app)
	require.NoError(t, err)
	leave()
}

func TestEnterNeeds_WhatAnArrowNames(
	t *testing.T,
) {
	declares := map[domain.Namespace][]domain.Namespace{needy: {tool, app}, single: {tool}}
	entered, names := enteredOver(t, &mocks.MockGraph{
		DeclaredFn: func(arrow *domain.Arrow) []domain.Namespace { return declares[arrow.Namespace] },
	})

	_, err := entered.EnterNeeds("add", &domain.Arrow{Namespace: single}, &domain.Arrow{Namespace: needy})
	require.EqualError(t, err, "cannot add: arrow is waiting for its app to be closed, to switch to another version")

	leave, err := entered.EnterNeeds("add", &domain.Arrow{Namespace: single})
	require.NoError(t, err)
	over, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = names.Take(over, tool)
	require.ErrorIs(t, err, context.Canceled, "it is needed until the row is written")
	leave()
	_, err = names.Take(over, tool)
	assert.NoError(t, err)
}

func planned(
	plans map[domain.Namespace]models.Plan,
	err error,
) *mocks.MockGraph {
	return &mocks.MockGraph{
		ResolveFn: func(_ context.Context, ns domain.Namespace) (models.Plan, error) { return plans[ns], err },
	}
}

func TestRefuseHeld(
	t *testing.T,
) {
	plans := map[domain.Namespace]models.Plan{needy: {{Namespace: tool}, {Namespace: app}}, single: {{Namespace: tool}}}
	tests := []struct {
		name  string
		names []domain.Namespace
		err   error
		want  error
	}{
		{name: "nothing", err: assert.AnError},
		{name: "no name that is held", names: []domain.Namespace{single}},
		{name: "the name itself", names: []domain.Namespace{app}, want: apperrors.ErrStateViolation},
		{name: "a dependency of a dependency", names: []domain.Namespace{single, needy}, want: apperrors.ErrStateViolation},
		{name: "what it needs can't be told", names: []domain.Namespace{single}, err: assert.AnError, want: assert.AnError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entered, _ := enteredOver(t, planned(plans, tt.err))

			assert.ErrorIs(t, entered.RefuseHeld(t.Context(), "install", tt.names), tt.want)
		})
	}
}
