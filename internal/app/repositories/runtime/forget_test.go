package runtime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestForget_ExistingRuntime_Forgets(
	t *testing.T,
) {
	forgotten := ""
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
		ForgetFn: func(_ context.Context, aggregateID string) error {
			forgotten = aggregateID
			return nil
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.Equal(t, testNs().String(), forgotten)
}

func TestForget_MissingRuntime_IsANoop(
	t *testing.T,
) {
	forgetCalled := false
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
		ForgetFn: func(_ context.Context, _ string) error {
			forgetCalled = true
			return nil
		},
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.False(t, forgetCalled)
}

func TestForget_ReleasesThePortsTheArrowHeld(
	t *testing.T,
) {
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
		ForgetFn: func(_ context.Context, _ string) error { return nil },
	}
	nb := &mocks.Netbridge{}
	repo := runtime.WithPorts(newRepoWithAssembler(t, ax, successAssembler()), nb)

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.Equal(t, []string{testNs().String()}, nb.Released())
}

func TestForget_MissingRuntime_StillReleasesPorts(
	t *testing.T,
) {
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
	}
	nb := &mocks.Netbridge{}
	repo := runtime.WithPorts(newRepoWithAssembler(t, ax, successAssembler()), nb)

	require.NoError(t, repo.Forget(context.Background(), testNs()))
	assert.Equal(t, []string{testNs().String()}, nb.Released())
}

func TestForget_ReleasePortsError_StopsBeforeForgetting(
	t *testing.T,
) {
	releaseErr := errors.New("release failed")
	forgetCalled := false
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
		ForgetFn: func(_ context.Context, _ string) error {
			forgetCalled = true
			return nil
		},
	}
	nb := &mocks.Netbridge{ReleaseErr: releaseErr}
	repo := runtime.WithPorts(newRepoWithAssembler(t, ax, successAssembler()), nb)

	err := repo.Forget(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, releaseErr)
	assert.False(t, forgetCalled, "a runtime whose ports could not be released must stay forgettable on retry")
}

func TestForget_ExistsError_Propagates(
	t *testing.T,
) {
	existsErr := errors.New("exists failed")
	ax := &appMocks.AsynxRuntime{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, existsErr },
	}
	repo := newRepoWithAssembler(t, ax, successAssembler())

	err := repo.Forget(context.Background(), testNs())
	require.Error(t, err)
	assert.ErrorIs(t, err, existsErr)
}

func forgetting(
	exists bool,
	err error,
) *appMocks.AsynxRuntime {
	return &appMocks.AsynxRuntime{
		ExistsFn: func(context.Context, string) (bool, error) { return exists, nil },
		ForgetFn: func(context.Context, string) error { return err },
	}
}

type removals struct {
	mocks.Transcript
	owners []domain.Namespace
}

func (r *removals) Remove(
	_ context.Context,
	owner domain.Namespace,
) error {
	r.owners = append(r.owners, owner)
	return nil
}

func TestForget_WhatTheArrowPrintedGoesOnlyWithIt(
	t *testing.T,
) {
	refused := errors.New("refused")
	tests := map[string]struct {
		exists bool
		err    error
		want   []domain.Namespace
	}{
		"with its runtime":        {true, nil, []domain.Namespace{testNs()}},
		"without a runtime":       {false, nil, []domain.Namespace{testNs()}},
		"not while the row stays": {true, refused, nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			ax := forgetting(tc.exists, tc.err)
			kept := &removals{}
			repo := runtime.WithTranscript(newRepoWithAssembler(t, ax, successAssembler()), kept)

			err := repo.Forget(t.Context(), testNs())

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, kept.owners)
		})
	}
}

// ─── Read paths ───────────────────────────────────────────────────────────────
