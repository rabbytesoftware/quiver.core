package arrowinternal_test

import (
	"context"
	"errors"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	arrowinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func namesNothing(
	context.Context,
	domain.Arrow,
) error {
	return nil
}

func registerHooks(
	t *testing.T,
	r arrowstore.Store,
	axArrow asynx.Asynx[domain.Arrow],
	v vault.Vault,
	hub apphub.WebSocketHub,
) arrowinternal.Hooks {
	t.Helper()
	hooks, err := arrowinternal.RegisterReactions(axArrow, r, v, hub, namesNothing)
	require.NoError(t, err)
	return hooks
}

func newTestAsynxArrow(
	t *testing.T,
) asynx.Asynx[domain.Arrow] {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domain.Arrow]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	return ax
}

func testNs() domain.Namespace {
	return domain.Namespace("github.com/user/repo@v1.0.0")
}

type emitArrowCmd struct {
	ns        domain.Namespace
	eventName string
}

func (c emitArrowCmd) AggregateID() string { return c.ns.String() }

func (c emitArrowCmd) EventName() string { return c.eventName }

func (c emitArrowCmd) ShouldSnapshot() bool { return false }

func (c emitArrowCmd) Validate(
	_ *domain.Arrow,
) error {
	return nil
}

func (c emitArrowCmd) EmitEvent(
	current *domain.Arrow,
) domain.Arrow {
	if current != nil {
		return *current
	}
	return domain.Arrow{Namespace: c.ns}
}

func TestOnArrowAdded_ErrorCallbackLogged(
	t *testing.T,
) {
	ns := testNs()
	cbErr := errors.New("callback error")
	errored := make(chan struct{}, 1)

	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
	hooks := registerHooks(t, &arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)

	require.NoError(t, hooks.OnArrowAdded(func(_ context.Context, _ domain.Namespace, _ domain.Arrow) error {
		errored <- struct{}{}
		return cbErr
	}))

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.added." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	select {
	case <-errored:
	default:
		t.Fatal("callback not called")
	}
}

func TestOnArrowUpdated_CallbackFires(
	t *testing.T,
) {
	ns := testNs()
	called := make(chan domain.Namespace, 1)

	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
	hooks := registerHooks(t, &arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)

	require.NoError(t, hooks.OnArrowUpdated(func(_ context.Context, n domain.Namespace, _ *domain.Arrow) error {
		called <- n
		return nil
	}))

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.advanced." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	select {
	case got := <-called:
		assert.Equal(t, ns, got)
	default:
		t.Fatal("OnArrowUpdated callback not called")
	}
}

func TestOnArrowUpdated_ErrorCallbackLogged(
	t *testing.T,
) {
	ns := testNs()
	errored := make(chan struct{}, 1)

	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
	hooks := registerHooks(t, &arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)

	require.NoError(t, hooks.OnArrowUpdated(func(_ context.Context, _ domain.Namespace, _ *domain.Arrow) error {
		errored <- struct{}{}
		return errors.New("update cb error")
	}))

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.advanced." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()

	select {
	case <-errored:
	default:
		t.Fatal("callback not called")
	}
}

func TestOnArrowRemoved_ErrorCallbackLogged(
	t *testing.T,
) {
	ns := testNs()
	errored := make(chan struct{}, 1)

	axArrow := newTestAsynxArrow(t)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })
	hooks := registerHooks(t, &arrowStoreMocks.MockCQRS{}, axArrow, nil, nil)

	require.NoError(t, hooks.OnArrowRemoved(func(_ context.Context, _ domain.Namespace) error {
		errored <- struct{}{}
		return errors.New("removed cb error")
	}))

	_, err := axArrow.Send(context.Background(), emitArrowCmd{ns: ns, eventName: "arrow.added." + ns.String()})
	require.NoError(t, err)
	axArrow.WaitPublish()
	require.NoError(t, axArrow.Forget(context.Background(), ns.String()))
	axArrow.WaitPublish()

	select {
	case <-errored:
	default:
		t.Fatal("callback not called")
	}
}
