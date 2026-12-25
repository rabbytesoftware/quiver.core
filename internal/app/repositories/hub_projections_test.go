package repositories_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	repositories "github.com/rabbytesoftware/quiver.core/internal/app/repositories"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestRegisterHubProjections_WiresWithoutError(
	t *testing.T,
) {
	c := newTestContainer(t)

	hub := &stubHub{}
	err := c.RegisterHubProjections(hub)
	require.NoError(t, err)
}

func TestRegisterHubProjections_PropagatesRegistrationErrors(
	t *testing.T,
) {
	boom := errors.New("register failed")

	runtimeHook := func(
		name string,
	) *ucmocks.MockRuntime {
		fail := func(
			_ func(
				context.Context,
				domainRuntime.ArrowRuntime,
			),
		) error {
			return boom
		}
		m := &ucmocks.MockRuntime{}
		switch name {
		case "begun":
			m.OnRuntimeBegunFn = fail
		case "ended":
			m.OnRuntimeEndedDurableFn = fail
		case "recovered":
			m.OnRuntimeRecoveredFn = fail
		case "detached":
			m.OnRuntimeDetachedFn = fail
		case "surface":
			m.OnRuntimeSurfaceSetFn = fail
		case "pid":
			m.OnRuntimePIDRecordedFn = fail
		case "outdated":
			m.OnRuntimeOutdatedFn = fail
		case "outdated cleared":
			m.OnRuntimeOutdatedClearedFn = fail
		case "step advanced":
			m.OnRuntimeStepAdvancedFn = fail
		case "preinstalled":
			m.OnRuntimePreinstalledFn = fail
		case "inherited":
			m.OnRuntimeInheritedFn = fail
		case "side changed":
			m.OnSideChangedFn = fail
		}
		return m
	}

	testCases := []struct {
		name       string
		downloads  ucmocks.MockDownloadQueue
		collection ucmocks.MockCollection
	}{
		{name: "begun"},
		{name: "ended"},
		{name: "recovered"},
		{name: "detached"},
		{name: "surface"},
		{name: "pid"},
		{name: "outdated"},
		{name: "outdated cleared"},
		{name: "step advanced"},
		{name: "preinstalled"},
		{name: "inherited"},
		{name: "side changed"},
		{
			name: "downloads changed",
			downloads: ucmocks.MockDownloadQueue{
				OnChangedFn: func(
					func(
						context.Context,
						downloadjob.Queue,
					),
				) error {
					return boom
				},
			},
		},
		{
			name: "downloads progressed",
			downloads: ucmocks.MockDownloadQueue{
				OnProgressFn: func(
					func(
						context.Context,
						string,
						downloadjob.Progress,
					),
				) error {
					return boom
				},
			},
		},
		{
			name: "collection followed",
			collection: ucmocks.MockCollection{
				OnCollectionFollowedFn: func(
					_ func(
						context.Context,
						domain.Collection,
					),
				) error {
					return boom
				},
			},
		},
		{
			name: "collection unfollowed",
			collection: ucmocks.MockCollection{
				OnCollectionUnfollowedFn: func(
					_ func(
						context.Context,
						domain.Namespace,
					),
				) error {
					return boom
				},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			c := &repositories.Container{
				Runtime:    runtimeHook(tc.name),
				Downloads:  &tc.downloads,
				Collection: &tc.collection,
			}

			err := c.RegisterHubProjections(&stubHub{})

			require.Error(t, err)
			assert.ErrorIs(t, err, boom)
		})
	}
}

func TestRegisterHubProjections_RegisteredHooksBroadcast(
	t *testing.T,
) {
	var (
		runtimeHooks []func(
			context.Context,
			domainRuntime.ArrowRuntime,
		)
		followedHook func(
			context.Context,
			domain.Collection,
		)
		unfollowedHook func(
			context.Context,
			domain.Namespace,
		)
	)

	captureRuntime := func(
		fn func(
			context.Context,
			domainRuntime.ArrowRuntime,
		),
	) error {
		runtimeHooks = append(runtimeHooks, fn)
		return nil
	}

	runtimeMock := &ucmocks.MockRuntime{
		OnRuntimeBegunFn:           captureRuntime,
		OnRuntimeEndedDurableFn:    captureRuntime,
		OnRuntimeRecoveredFn:       captureRuntime,
		OnRuntimeDetachedFn:        captureRuntime,
		OnRuntimeSurfaceSetFn:      captureRuntime,
		OnRuntimePIDRecordedFn:     captureRuntime,
		OnRuntimeOutdatedFn:        captureRuntime,
		OnRuntimeOutdatedClearedFn: captureRuntime,
		OnRuntimeStepAdvancedFn:    captureRuntime,
		OnRuntimePreinstalledFn:    captureRuntime,
		MockSwitchedRuntime:        ucmocks.MockSwitchedRuntime{OnRuntimeInheritedFn: captureRuntime},
		MockRunning:                ucmocks.MockRunning{OnSideChangedFn: captureRuntime},
	}
	collectionMock := &ucmocks.MockCollection{
		OnCollectionFollowedFn: func(
			fn func(
				context.Context,
				domain.Collection,
			),
		) error {
			followedHook = fn
			return nil
		},
		OnCollectionUnfollowedFn: func(
			fn func(
				context.Context,
				domain.Namespace,
			),
		) error {
			unfollowedHook = fn
			return nil
		},
	}

	c := &repositories.Container{Runtime: runtimeMock, Collection: collectionMock, Downloads: &ucmocks.MockDownloadQueue{}}
	hub := &stubHub{}
	require.NoError(t, c.RegisterHubProjections(hub))

	require.Len(t, runtimeHooks, 12)
	for _, fn := range runtimeHooks {
		fn(context.Background(), domainRuntime.ArrowRuntime{})
	}
	assert.Equal(t, int32(12), hub.runtimeBroadcasts.Load())

	require.NotNil(t, followedHook)
	require.NotNil(t, unfollowedHook)
	followedHook(context.Background(), domain.Collection{})
	unfollowedHook(context.Background(), domain.Namespace("github.com/user/q"))
	assert.Equal(t, int32(2), hub.quiverBroadcasts.Load())
}

func TestRegisterHubProjections_DownloadsReachTheHub(
	t *testing.T,
) {
	hub := &stubHub{downloads: make(chan apphub.DownloadEvent, 2)}
	queue := downloadjob.Queue{Paused: true}
	progress := downloadjob.Progress{Received: 5}
	c := &repositories.Container{
		Runtime:    &ucmocks.MockRuntime{},
		Collection: &ucmocks.MockCollection{},
		Downloads: &ucmocks.MockDownloadQueue{
			OnChangedFn: func(react func(
				context.Context,
				downloadjob.Queue,
			),
			) error {
				react(t.Context(), queue)
				return nil
			},
			OnProgressFn: func(react func(
				context.Context,
				string,
				downloadjob.Progress,
			),
			) error {
				react(t.Context(), "job-1", progress)
				return nil
			},
		},
	}

	require.NoError(t, c.RegisterHubProjections(hub))

	assert.Equal(t, apphub.DownloadEvent{Queue: queue}, <-hub.downloads)
	assert.Equal(t, apphub.DownloadEvent{JobID: "job-1", Progress: &progress}, <-hub.downloads)
}
