package lifecycle_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func ownRow(
	t *testing.T,
	state domain.ArrowState,
	kind domain.SelectorKind,
) *switching {
	t.Helper()
	s := switchingFrom(t, state)
	s.own.Own = bareRow
	s.arrow.FetchVersionFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (manifest.Fetched, error) {
		return manifest.Fetched{Arrow: &domain.Arrow{Namespace: ns, SelectorKind: kind}}, nil
	}
	return s
}

func TestSwitch_CoresOwnRow_FollowsTheChannelAndUpdates(
	t *testing.T,
) {
	s := ownRow(t, domain.ArrowStateReady, domain.SelectorPointerChannel)
	s.arrow.ResolveCataloguedFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (domain.Namespace, error) {
		if ns == bareRow {
			return row, nil
		}
		return ns, nil
	}

	job, queued, err := s.lc.Switch(t.Context(), bareRow, "nightly", nil)

	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, downloadjob.VerbUpdate, job.Verb)
	assert.Equal(t, switchedRow, job.Namespace)
	assert.Equal(t, []string{"nightly"}, s.own.Followed)
	assert.Empty(t, s.arrow.Retargeted)
	leave, err := s.lc.EnterName("add", row)
	require.NoError(t, err, "the name is free again")
	leave()
}

func TestSwitch_CoresOwnRow_Refused(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		state    domain.ArrowState
		kind     domain.SelectorKind
		selector string
		change   func(
			s *switching,
		)
		want     error
		followed []string
	}{
		{name: "no selector", state: domain.ArrowStateReady, change: nothing, want: apperrors.ErrInvalidNamespace},
		{name: "one release", state: domain.ArrowStateReady, kind: domain.SelectorTagPin, selector: "v2", change: nothing, want: apperrors.ErrChannelNotFound},
		{name: "the channel it follows", state: domain.ArrowStateReady, kind: domain.SelectorOrderedChannel, selector: row.Ref(), change: nothing, want: apperrors.ErrAlreadyExists},
		{name: "it updates", state: domain.ArrowStateUpdating, kind: domain.SelectorOrderedChannel, selector: "nightly", change: nothing, want: apperrors.ErrStateViolation},
		{name: "its state can't be read", kind: domain.SelectorOrderedChannel, selector: "nightly", change: unreadableState, want: assert.AnError},
		{name: "the version can't be read", state: domain.ArrowStateReady, selector: "nightly", change: silentHost, want: apperrors.ErrFetchFailed},
		{name: "it can't be written", state: domain.ArrowStateReady, kind: domain.SelectorOrderedChannel, selector: "nightly", change: lockedSetting, want: assert.AnError, followed: []string{"nightly"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			s := ownRow(t, tc.state, tc.kind)
			tc.change(s)

			_, queued, err := s.lc.Switch(t.Context(), row, tc.selector, nil)

			require.ErrorIs(t, err, tc.want)
			assert.False(t, queued)
			assert.Equal(t, tc.followed, s.own.Followed)
		})
	}
}

func nothing(
	*switching,
) {
}

func unreadableState(
	s *switching,
) {
	s.runtime.GetStateFn = func(
		context.Context,
		domain.Namespace,
	) (domain.ArrowState, error) {
		return "", assert.AnError
	}
}

func silentHost(
	s *switching,
) {
	s.arrow.FetchVersionFn = func(
		context.Context,
		domain.Namespace,
	) (manifest.Fetched, error) {
		return manifest.Fetched{}, apperrors.ErrFetchFailed
	}
}

func lockedSetting(
	s *switching,
) {
	s.own.FollowErr = assert.AnError
}

func TestSwitch_CoresOwnRowWaitsForItsUpdate(
	t *testing.T,
) {
	s := ownRow(t, domain.ArrowStateReady, domain.SelectorOrderedChannel)
	require.NoError(t, s.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbUpdate}))

	same, queued, err := s.lc.Switch(t.Context(), row, row.Ref(), nil)
	require.NoError(t, err)
	assert.True(t, queued)
	assert.Equal(t, "a", same.ID)

	_, _, err = s.lc.Switch(t.Context(), row, "nightly", nil)
	require.ErrorIs(t, err, apperrors.ErrStateViolation)
	assert.Empty(t, s.own.Followed)
}

func TestSwitch_CoresOwnRowIsHeld_IsRefused(
	t *testing.T,
) {
	s := ownRow(t, domain.ArrowStateReady, domain.SelectorOrderedChannel)
	inside, err := s.lc.EnterName("add", row)
	require.NoError(t, err)
	defer inside()
	ctx, leave := context.WithCancel(t.Context())
	leave()

	_, _, err = s.lc.Switch(ctx, row, "nightly", nil)

	require.Error(t, err)
	assert.Empty(t, s.own.Followed)
}

func TestSwitch_CoresOwnRowAndAQueueThatCannotBeRead_IsRefused(
	t *testing.T,
) {
	own := &mocks.MockOwnRow{Own: bareRow}
	lc := lifecycle.New(cataloguedArrow(), &mocks.MockRuntime{}, &mocks.MockGraph{}, nil, nil, unreadableQueue{jobQueue: openQueue(t)}, t.TempDir(), own)

	_, _, err := lc.Switch(t.Context(), row, "nightly", nil)

	require.ErrorIs(t, err, assert.AnError)
	assert.Empty(t, own.Followed)
}

func TestSwitch_AnUpdateOfCoreIsQueuedWhileItWaitsForTheName_IsRefused(
	t *testing.T,
) {
	s := ownRow(t, domain.ArrowStateReady, domain.SelectorOrderedChannel)
	leave, err := s.lc.EnterName("update", row)
	require.NoError(t, err)
	refused := make(chan error, 1)
	go func() {
		_, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
		refused <- err
	}()

	require.NoError(t, s.queue.Enqueue(t.Context(), downloadjob.Job{ID: "a", Namespace: row, Verb: downloadjob.VerbUpdate}))
	leave()

	require.ErrorIs(t, <-refused, apperrors.ErrStateViolation)
	assert.Empty(t, s.own.Followed)
}
