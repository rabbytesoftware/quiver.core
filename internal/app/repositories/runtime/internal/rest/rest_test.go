package rest_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/rest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const app = domain.Namespace("github.com/user/repo@v1.0.0")

type reading struct {
	row *domainRuntime.ArrowRuntime
	err error
}

func (r reading) current(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return r.row, r.err
}

func TestIsAtRest(
	t *testing.T,
) {
	run := &domainRuntime.Execution{ID: "run"}
	testCases := []struct {
		name string
		row  *domainRuntime.ArrowRuntime
		want bool
	}{
		{"never installed", nil, true},
		{"ready", &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, true},
		{"outdated", &domainRuntime.ArrowRuntime{State: domain.ArrowStateOutdated}, true},
		{"nothing installed", &domainRuntime.ArrowRuntime{State: domain.ArrowStateAbsent}, true},
		{"running", &domainRuntime.ArrowRuntime{State: domain.ArrowStateRunning, Execution: run}, false},
		{"left running", &domainRuntime.ArrowRuntime{State: domain.ArrowStateDetached}, false},
		{"a method beside it", &domainRuntime.ArrowRuntime{State: domain.ArrowStateReady, SideRun: run}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			got, err := rest.New(reading{row: tc.row}.current, nil).IsAtRest(t.Context(), app)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestIsAtRest_CannotBeRead(
	t *testing.T,
) {
	got, err := rest.New(reading{err: assert.AnError}.current, nil).IsAtRest(t.Context(), app)

	require.ErrorIs(t, err, assert.AnError)
	assert.False(t, got)
}

func TestAwaitRest_AsksForItsOwnRow(
	t *testing.T,
) {
	until := func(
		ctx context.Context,
		ns domain.Namespace,
		isOver func(
			ctx context.Context,
		) (bool, error),
	) error {
		over, err := isOver(ctx)
		assert.Equal(t, app, ns)
		assert.True(t, over)
		return err
	}

	require.NoError(t, rest.New(reading{}.current, until).AwaitRest(t.Context(), app))
	require.ErrorIs(t, rest.New(reading{err: assert.AnError}.current, func(
		ctx context.Context,
		_ domain.Namespace,
		isOver func(
			ctx context.Context,
		) (bool, error),
	) error {
		_, err := isOver(ctx)
		return err
	}).AwaitRest(t.Context(), app), assert.AnError)
}
