package arrowinternal_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	arrowMocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	arrowinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type recordingHub struct {
	mu     sync.Mutex
	events []apphub.ArrowEvent
}

func (h *recordingHub) BroadcastArrow(
	e apphub.ArrowEvent,
) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, e)
}

func (h *recordingHub) BroadcastArrowRuntime(
	_ domainRuntime.ArrowRuntime,
) {
}

func (h *recordingHub) BroadcastCollection(
	_ apphub.CollectionEvent,
) {
}

func (h *recordingHub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.events)
}

func (h *recordingHub) kinds() []apphub.CatalogEventKind {
	h.mu.Lock()
	defer h.mu.Unlock()
	kinds := make([]apphub.CatalogEventKind, 0, len(h.events))
	for _, e := range h.events {
		kinds = append(kinds, e.Kind)
	}
	return kinds
}

type observation struct {
	projected  int32
	broadcasts int
}

func TestProjectAdded_ReactionsRunBeforeReadModelAndBroadcast(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	hub := &recordingHub{}
	var projected atomic.Int32
	r := &arrowStoreMocks.MockCQRS{
		ProjectFn: func(_ context.Context, _ domain.Arrow) error {
			projected.Add(1)
			return nil
		},
	}
	hooks := registerHooks(t, r, axArrow, nil, hub)

	seen := make(chan observation, 1)
	require.NoError(t, hooks.OnArrowAdded(func(_ context.Context, _ domain.Namespace, _ domain.Arrow) error {
		seen <- observation{projected: projected.Load(), broadcasts: hub.count()}
		return nil
	}))

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.added." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	select {
	case got := <-seen:
		assert.Zero(t, got.projected, "the arrow was readable before its reactions had run")
		assert.Zero(t, got.broadcasts, "the arrow was announced before its reactions had run")
	default:
		t.Fatal("OnArrowAdded reaction never ran")
	}

	assert.Equal(t, int32(1), projected.Load())
	assert.Equal(t, 1, hub.count())
}

func TestProjectUpdated_ReactionsRunBeforeReadModelAndBroadcast(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	hub := &recordingHub{}
	var projected atomic.Int32
	r := &arrowStoreMocks.MockCQRS{
		ProjectFn: func(_ context.Context, _ domain.Arrow) error {
			projected.Add(1)
			return nil
		},
	}
	hooks := registerHooks(t, r, axArrow, nil, hub)

	seen := make(chan observation, 1)
	require.NoError(t, hooks.OnArrowUpdated(func(_ context.Context, _ domain.Namespace, _ *domain.Arrow) error {
		seen <- observation{projected: projected.Load(), broadcasts: hub.count()}
		return nil
	}))

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.advanced." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	select {
	case got := <-seen:
		assert.Zero(t, got.projected)
		assert.Zero(t, got.broadcasts)
	default:
		t.Fatal("OnArrowUpdated reaction never ran")
	}

	assert.Equal(t, int32(1), projected.Load())
}

func TestProjectInstalled_WritesReadModelAndAnnounces(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	hub := &recordingHub{}
	var projected atomic.Int32
	r := &arrowStoreMocks.MockCQRS{
		ProjectFn: func(_ context.Context, _ domain.Arrow) error {
			projected.Add(1)
			return nil
		},
	}
	registerHooks(t, r, axArrow, nil, hub)

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.installed." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	assert.Equal(t, int32(1), projected.Load())
	assert.Equal(t, []apphub.CatalogEventKind{apphub.CatalogUpserted}, hub.kinds())
}

func TestProjectUninstalled_WritesReadModelAndAnnounces(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	hub := &recordingHub{}
	var projected atomic.Int32
	r := &arrowStoreMocks.MockCQRS{
		ProjectFn: func(_ context.Context, _ domain.Arrow) error {
			projected.Add(1)
			return nil
		},
	}
	registerHooks(t, r, axArrow, nil, hub)

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.uninstalled." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	assert.Equal(t, int32(1), projected.Load())
	assert.Equal(t, []apphub.CatalogEventKind{apphub.CatalogUpserted}, hub.kinds())
}

func projectingTo(
	projected chan<- domain.Arrow,
) *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{ProjectFn: func(_ context.Context, arrow domain.Arrow) error {
		projected <- arrow
		return nil
	}}
}

func shutDownAfter(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
) {
	t.Helper()
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
}

func TestProject_WhatACheckLearnedIsWrittenAndAnnounced(
	t *testing.T,
) {
	for _, topic := range []string{"arrow.stars_checked.", "arrow.measured."} {
		t.Run(topic, func(t *testing.T) {
			ns := testNs()
			axArrow := newTestAsynxArrow(t)
			shutDownAfter(t, axArrow)
			hub := &recordingHub{}
			projected := make(chan domain.Arrow, 1)
			registerHooks(t, projectingTo(projected), axArrow, nil, hub)

			_, err := axArrow.SendWait(context.Background(), emitArrowCmd{ns: ns, eventName: topic + ns.String()})
			require.NoError(t, err)

			assert.Equal(t, []apphub.ArrowEvent{{Kind: apphub.CatalogUpserted, Arrow: <-projected}}, hub.events)
		})
	}
}

func TestProjectAvailableChecked_WritesReadModelAndAnnounces(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	hub := &recordingHub{}
	var projected atomic.Int32
	r := &arrowStoreMocks.MockCQRS{
		ProjectFn: func(_ context.Context, _ domain.Arrow) error {
			projected.Add(1)
			return nil
		},
	}
	registerHooks(t, r, axArrow, nil, hub)

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.available_checked." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	assert.Equal(t, int32(1), projected.Load())
	assert.Equal(t, []apphub.CatalogEventKind{apphub.CatalogUpserted}, hub.kinds())
}

func TestProjectAdded_ReadModelFailureIsNotAnnounced(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	hub := &recordingHub{}
	r := &arrowStoreMocks.MockCQRS{
		ProjectFn: func(_ context.Context, _ domain.Arrow) error {
			return errors.New("disk full")
		},
	}
	registerHooks(t, r, axArrow, nil, hub)

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.added." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	assert.Zero(t, hub.count(), "a read model that was never written must not be announced")
}

func TestProjectForgotten_ReadModelClearedBeforeReactions(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	hub := &recordingHub{}
	var forgotten atomic.Int32
	r := &arrowStoreMocks.MockCQRS{
		ProjectForgetFn: func(_ context.Context, _ domain.Arrow) error {
			forgotten.Add(1)
			return nil
		},
	}
	hooks := registerHooks(t, r, axArrow, nil, hub)

	seen := make(chan observation, 1)
	require.NoError(t, hooks.OnArrowRemoved(func(_ context.Context, _ domain.Namespace) error {
		seen <- observation{projected: forgotten.Load(), broadcasts: hub.count()}
		return nil
	}))

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.added." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()
	require.NoError(t, axArrow.Forget(context.Background(), ns.String()))
	axArrow.WaitPublish()

	select {
	case got := <-seen:
		assert.Equal(t, int32(1), got.projected,
			"the arrow was still readable while its edges were being torn down")
		assert.Equal(t, 1, got.broadcasts,
			"only the add should have been announced by the time the reaction ran")
	default:
		t.Fatal("OnArrowRemoved reaction never ran")
	}

	assert.Equal(t, []apphub.CatalogEventKind{apphub.CatalogUpserted, apphub.CatalogRemoved}, hub.kinds())
}

func TestProjectForgotten_ReadModelFailureKeepsReactionsAndBroadcast(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	hub := &recordingHub{}
	r := &arrowStoreMocks.MockCQRS{
		ProjectForgetFn: func(_ context.Context, _ domain.Arrow) error {
			return errors.New("db closed")
		},
	}
	hooks := registerHooks(t, r, axArrow, nil, hub)

	var reacted atomic.Int32
	require.NoError(t, hooks.OnArrowRemoved(func(_ context.Context, _ domain.Namespace) error {
		reacted.Add(1)
		return nil
	}))

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.added." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()
	require.NoError(t, axArrow.Forget(context.Background(), ns.String()))
	axArrow.WaitPublish()

	assert.Zero(t, reacted.Load(),
		"edges must survive a row that is still readable")
	assert.Equal(t, []apphub.CatalogEventKind{apphub.CatalogUpserted}, hub.kinds())
}

func TestProjectForgotten_ReleasesVaultWorkDir(
	t *testing.T,
) {
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	v := &workDirVault{Vault: &mocks.Vault{}}
	r := &arrowStoreMocks.MockCQRS{}
	registerHooks(t, r, axArrow, v, nil)

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.added." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()
	require.NoError(t, axArrow.Forget(context.Background(), ns.String()))
	axArrow.WaitPublish()

	assert.Equal(t, []domain.Namespace{ns}, v.released(),
		"forgetting an arrow must release its work dir")
}

func listing(
	views []models.ArrowView,
	err error,
) func(context.Context, *bool) ([]models.ArrowView, error) {
	return func(context.Context, *bool) ([]models.ArrowView, error) { return views, err }
}

func forgetFrom(
	t *testing.T,
	rows *arrowStoreMocks.MockCQRS,
) *workDirVault {
	t.Helper()
	ctx := context.Background()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	v := &workDirVault{Vault: &mocks.Vault{}}
	registerHooks(t, rows, axArrow, v, nil)
	_, err := axArrow.Send(ctx, emitArrowCmd{ns: testNs(), eventName: "arrow.added." + testNs().String()})
	require.NoError(t, err)
	axArrow.WaitPublish()
	require.NoError(t, axArrow.Forget(ctx, testNs().String()))
	axArrow.WaitPublish()
	return v
}

func TestProjectForgotten_NamesTheRowsThatMayOwnTheWorkDir(
	t *testing.T,
) {
	broken := errors.New("disk full")
	beta, other := domain.Namespace("github.com/user/repo@beta"), domain.Namespace("github.com/user/other@stable")
	views := []models.ArrowView{
		{Versions: []models.VersionView{{Namespace: rollingNs()}, {Namespace: beta}}},
		{Versions: []models.VersionView{{Namespace: other}}},
	}
	tests := []struct {
		name    string
		listErr error
		want    []domain.Namespace
	}{
		{name: "every version", want: []domain.Namespace{rollingNs(), beta, other}},
		{name: "a catalog that can't be read", listErr: broken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := &arrowStoreMocks.MockCQRS{}
			rows.ListFn = listing(views, tt.listErr)

			v := forgetFrom(t, rows)

			assert.Equal(t, []domain.Namespace{testNs()}, v.released())
			assert.Equal(t, tt.want, v.others)
			assert.ErrorIs(t, v.listErr, tt.listErr)
		})
	}
}

func TestProjectAvailableChecked_ReachesTheReadModel(
	t *testing.T,
) {
	ns := rollingNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	var mu sync.Mutex
	var projected []domain.Arrow
	r := &arrowStoreMocks.MockCQRS{
		ProjectFn: func(_ context.Context, a domain.Arrow) error {
			mu.Lock()
			defer mu.Unlock()
			projected = append(projected, a)
			return nil
		},
	}
	hub := &recordingHub{}
	registerHooks(t, r, axArrow, nil, hub)

	judged := domain.Resolved{Ref: "nightly-latest", Commit: "old111"}
	seedSelectorRow(t, axArrow, ns, domain.SelectorPin, judged)
	available := &domain.Available{Ref: "nightly-latest", Commit: "new222"}
	_, err := axArrow.SendWait(context.Background(), arrowcmds.RecordAvailable{Namespace: ns, Available: available, JudgedResolved: judged})
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, projected, 2)
	assert.Equal(t, available, projected[1].Available)
	assert.Equal(t, []apphub.CatalogEventKind{apphub.CatalogUpserted, apphub.CatalogUpserted}, hub.kinds())
}

func TestProjectRetargeted_AnnouncesTheRowItReplacesOnce(
	t *testing.T,
) {
	ctx := context.Background()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(ctx) })
	hub := &recordingHub{}
	hooks := registerHooks(t, &arrowStoreMocks.MockCQRS{}, axArrow, nil, hub)
	var added []domain.Namespace
	require.NoError(t, hooks.OnArrowAdded(func(_ context.Context, ns domain.Namespace, _ domain.Arrow) error {
		added = append(added, ns)
		return nil
	}))

	_, err := axArrow.SendWait(ctx, arrowcmds.Retarget{
		Previous: domain.Arrow{Namespace: testNs()},
		Next:     domain.Arrow{Namespace: rollingNs()},
	})
	require.NoError(t, err)
	_, err = axArrow.SendWait(ctx, arrowcmds.SetUserInstalled{Namespace: rollingNs()})
	require.NoError(t, err)

	assert.Equal(t, []domain.Namespace{rollingNs()}, added)
	assert.Equal(t, []apphub.ArrowEvent{
		{
			Kind:     apphub.CatalogUpserted,
			Arrow:    domain.Arrow{Namespace: rollingNs(), SwitchedFrom: testNs()},
			Replaces: testNs(),
		},
		{
			Kind:  apphub.CatalogUpserted,
			Arrow: domain.Arrow{Namespace: rollingNs(), SwitchedFrom: testNs(), UserInstalled: true},
		},
	}, hub.events)
}

type workDirVault struct {
	*mocks.Vault
	mu      sync.Mutex
	deleted []domain.Namespace
	others  []domain.Namespace
	listErr error
}

func (v *workDirVault) DeleteWorkDir(
	ctx context.Context,
	ns domain.Namespace,
	catalog func(
		ctx context.Context,
	) ([]domain.Namespace, error),
) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.deleted = append(v.deleted, ns)
	v.others, v.listErr = catalog(ctx)
	return errors.New("workdir busy")
}

func (v *workDirVault) released() []domain.Namespace {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.deleted)
}

func rollingNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@nightly-latest")
}

func seedSelectorRow(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
	ns domain.Namespace,
	kind domain.SelectorKind,
	resolved domain.Resolved,
) {
	t.Helper()
	_, err := axArrow.SendWait(context.Background(), arrowcmds.AddArrow{
		Namespace:     ns,
		ArrowMeta:     domain.ArrowMeta{Name: "Old"},
		DirectInstall: true,
		SelectorKind:  kind,
		Resolved:      resolved,
	})
	require.NoError(t, err)
}

func TestProjectUsage_WritesReadModelAndAnnounces(
	t *testing.T,
) {
	for _, topic := range []string{"arrow.user_installed.", "arrow.last_used."} {
		t.Run(topic, func(t *testing.T) {
			assert.Equal(t, []apphub.CatalogEventKind{apphub.CatalogUpserted}, announcedOn(t, topic))
		})
	}
}

func announcedOn(
	t *testing.T,
	topic string,
) []apphub.CatalogEventKind {
	t.Helper()
	ns := testNs()
	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
	hub := &recordingHub{}
	registerHooks(t, &arrowStoreMocks.MockCQRS{}, axArrow, nil, hub)

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: topic + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()
	return hub.kinds()
}

func TestRegisterReactions_SubscriptionRefused_ReturnsError(
	t *testing.T,
) {
	refused := errors.New("asynx is shutting down")
	testCases := []struct {
		name    string
		axArrow *arrowMocks.AsynxArrow
	}{
		{name: "a topic", axArrow: &arrowMocks.AsynxArrow{
			SubscribeFn: func(
				string,
				asynxModels.ProjectionHandler[domain.Arrow],
				...asynxModels.SubscriptionOpt[domain.Arrow],
			) (string, error) {
				return "", refused
			},
		}},
		{name: "the forget", axArrow: &arrowMocks.AsynxArrow{
			OnForgetFn: func(asynxModels.ForgetHandler[domain.Arrow]) (string, error) { return "", refused },
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := arrowinternal.RegisterReactions(tc.axArrow, &arrowStoreMocks.MockCQRS{}, nil, nil)

			require.ErrorIs(t, err, refused)
		})
	}
}
