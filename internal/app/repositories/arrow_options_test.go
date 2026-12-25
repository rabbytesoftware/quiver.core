package repositories

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	adapterSQLite "github.com/rabbytesoftware/quiver.core/internal/adapter/store/sqlite"
	repoarrow "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type probingWizard struct {
	wizard.Wizard
	asked []wizard.RunRequest
	err   error
}

func (w *probingWizard) Probe(
	_ context.Context,
	req wizard.RunRequest,
) error {
	w.asked = append(w.asked, req)
	return w.err
}

func newAsynx[T any](
	t *testing.T,
) asynx.Asynx[T] {
	t.Helper()
	events, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	snapshots, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[T]().
		WithEventStore(events).
		WithSnapshotStore(snapshots).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })
	return ax
}

func detectableManifest() []byte {
	return []byte(strings.Replace(
		string(mocks.ReleaseManifest("Detectable")),
		"    lifecycle:\n",
		`    lifecycle:
      preinstalled:
        - type: run
          title: Detect
          command: "true"
          timeout: 5s
          exit_on_failure: true
`, 1,
	))
}

func TestArrowOptions_WithoutAWizard_DetectNothing(
	t *testing.T,
) {
	interval := time.Hour

	assert.Len(t, arrowOptions(nil, nil, domain.CurrentOS(), nil, nil), 2)
	assert.Len(t, arrowOptions(nil, nil, domain.CurrentOS(), &interval, nil), 3)
}

func TestArrowOptions_TheWizardsAnswerDecidesTheState(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		answer    error
		wantState domain.ArrowState
		wantFound bool
	}{
		{name: "detected", wantState: domain.ArrowStateReady, wantFound: true},
		{name: "not detected", answer: wizard.ErrVacuousProbe},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			ctx := context.Background()
			ns := domain.Namespace("github.com/user/repo@v1.0.0")
			db, err := adapterSQLite.OpenDB(":memory:")
			require.NoError(t, err)
			axRuntime := newAsynx[domainRuntime.ArrowRuntime](t)
			w := &probingWizard{err: tc.answer}
			host := &mocks.CloneOnlyHost{
				Manifests: map[string][]byte{"v1.0.0": detectableManifest()},
				Snapshot:  domain.RefSnapshot{Head: "main", Tags: map[string]string{"v1.0.0": "c1"}},
			}
			cat, err := repoarrow.New(db, newAsynx[domain.Arrow](t), &mocks.Vault{}, host.Manifold(), nil,
				arrowOptions(w, axRuntime, domain.CurrentOS(), nil, nil)...)
			require.NoError(t, err)

			require.NoError(t, cat.Add(ctx, ns))

			require.Len(t, w.asked, 1)
			assert.Equal(t, ns, w.asked[0].Namespace)
			assert.Len(t, w.asked[0].Steps, 1)
			assert.Empty(t, w.asked[0].WorkDir)
			got, err := axRuntime.Get(ctx, ns.String())
			assert.Equal(t, tc.wantFound, err == nil)
			assert.Equal(t, tc.wantState, got.State)
		})
	}
}
