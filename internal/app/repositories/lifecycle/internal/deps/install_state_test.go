package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestStateNeedsInstall(
	t *testing.T,
) {
	testCases := []struct {
		state domain.ArrowState
		err   error
		want  bool
	}{
		{state: "", want: true},
		{state: domain.ArrowStateAbsent, want: true},
		{state: domain.ArrowStateInstalling, want: true},
		{state: domain.ArrowStateRemoved, want: true},
		{state: domain.ArrowStateReady},
		{state: domain.ArrowStateRunning},
		{state: domain.ArrowStateOutdated},
		{state: domain.ArrowStateUpdating},
		{state: domain.ArrowStateAbsent, err: assert.AnError},
	}
	runtimeAt := func(state domain.ArrowState, err error) *mocks.MockRuntime {
		return &mocks.MockRuntime{GetStateFn: func(context.Context, domain.Namespace) (domain.ArrowState, error) { return state, err }}
	}
	for _, tc := range testCases {
		t.Run(string(tc.state), func(t *testing.T) {
			got, err := stateNeedsInstall(t.Context(), runtimeAt(tc.state, tc.err), "github.com/u/dep@v1")

			assert.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestIsCatalogued(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		declared domain.Namespace
		exists   bool
		err      error
		want     bool
	}{
		{name: "in the catalog", declared: "github.com/u/dep@v1", exists: true, want: true},
		{name: "not in the catalog", declared: "github.com/u/dep@v1"},
		{name: "without a version it is no row yet", declared: "github.com/u/dep", exists: true},
		{name: "the catalog cannot be read", declared: "github.com/u/dep@v1", err: assert.AnError},
	}
	catalogOf := func(exists bool, err error) *mocks.MockArrow {
		return &mocks.MockArrow{ExistsFn: func(context.Context, domain.Namespace) (bool, error) { return exists, err }}
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := isCatalogued(t.Context(), catalogOf(tc.exists, tc.err), tc.declared)

			assert.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
		})
	}
}
