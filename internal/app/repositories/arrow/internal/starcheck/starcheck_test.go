package starcheck_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/starcheck"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	stable  = domain.Namespace("github.com/u/r@stable")
	nightly = domain.Namespace("github.com/u/r@nightly")
	fork    = domain.Namespace("github.com/fork/r@stable")
)

var now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

type host struct {
	mocks.Manifold
	stars *int
	err   error

	mu       sync.Mutex
	requests []domain.Namespace
	gate     chan struct{}
}

func newHost() *host {
	gate := make(chan struct{})
	close(gate)
	return &host{gate: gate}
}

func (h *host) RepoMetadata(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RepoMetadata, error) {
	h.mu.Lock()
	h.requests = append(h.requests, ns)
	h.mu.Unlock()

	select {
	case <-h.gate:
		return domain.RepoMetadata{Stars: h.stars}, h.err
	case <-ctx.Done():
		return domain.RepoMetadata{}, ctx.Err()
	}
}

func (h *host) hold() {
	h.gate = make(chan struct{})
}

func (h *host) answer() {
	close(h.gate)
}

func (h *host) asked() []domain.Namespace {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.requests
}

type bench struct {
	t       *testing.T
	axArrow asynx.Asynx[domain.Arrow]
	rows    []domain.Namespace
	host    *host
	vault   *mocks.Vault
	clock   time.Time
}

func newBench(
	t *testing.T,
	rows ...arrowcmds.AddArrow,
) *bench {
	t.Helper()
	es, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = es.Close() })
	ss, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	axArrow, err := asynx.New[domain.Arrow]().
		WithEventStore(es).
		WithSnapshotStore(ss).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = axArrow.Shutdown(context.Background()) })

	b := &bench{t: t, axArrow: axArrow, host: newHost(), vault: &mocks.Vault{}, clock: now}
	for _, row := range rows {
		b.add(row)
	}
	return b
}

func (b *bench) add(
	row arrowcmds.AddArrow,
) {
	b.t.Helper()
	_, err := b.axArrow.SendWait(context.Background(), row)
	require.NoError(b.t, err)
	b.rows = append(b.rows, row.Namespace)
}

func (b *bench) list(
	ctx context.Context,
	repository domain.Namespace,
) (rows []domain.Arrow, err error) {
	for _, ns := range b.rows {
		row, err := b.axArrow.Get(ctx, ns.String())
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return slices.DeleteFunc(rows, func(row domain.Arrow) bool {
		return row.Namespace.GetQUID() != repository.GetQUID()
	}), nil
}

func (b *bench) check() starcheck.StarCheck {
	return starcheck.New(
		&arrowStoreMocks.MockCQRS{ListRepositoryFn: b.list},
		b.axArrow,
		b.vault,
		b.host,
		func() time.Time { return b.clock },
	)
}

func (b *bench) row(
	ns domain.Namespace,
) domain.Arrow {
	b.t.Helper()
	arrow, err := b.axArrow.Get(context.Background(), ns.String())
	require.NoError(b.t, err)
	return arrow
}

func (b *bench) open(
	ns domain.Namespace,
) {
	b.t.Helper()
	check := b.check()
	check.CheckStars(context.Background(), b.row(ns))
	synctest.Wait()
}

func starred(
	ns domain.Namespace,
	stars *int,
	checkedAt time.Time,
) domain.Arrow {
	return domain.Arrow{Namespace: ns, Stars: stars, StarsCheckedAt: checkedAt}
}

func TestCheckStars_OneRequestServesEveryVersionOfTheRepository(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(
			t,
			arrowcmds.AddArrow{Namespace: stable},
			arrowcmds.AddArrow{Namespace: nightly},
			arrowcmds.AddArrow{Namespace: fork},
		)
		b.host.stars = new(120)

		b.open(stable)

		assert.Equal(t, []domain.Arrow{
			starred(stable, new(120), now),
			starred(nightly, new(120), now),
			starred(fork, nil, time.Time{}),
		}, []domain.Arrow{b.row(stable), b.row(nightly), b.row(fork)})
		assert.Equal(t, []domain.Namespace{"github.com/u/r"}, b.host.asked())
	})
}

func TestCheckStars_AHundredReadsAreOneRequest(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{Namespace: stable})
		b.host.stars = new(120)
		check := b.check()
		read := b.row(stable)

		for range 100 {
			check.CheckStars(context.Background(), read)
		}
		synctest.Wait()
		for range 100 {
			b.open(stable)
		}

		assert.Len(t, b.host.asked(), 1)
	})
}

func TestCheckStars_TwoPagesOpenedAtOnceShareTheRequest(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{Namespace: stable}, arrowcmds.AddArrow{Namespace: nightly})
		b.host.stars = new(120)
		b.host.hold()
		check := b.check()

		check.CheckStars(context.Background(), b.row(stable))
		synctest.Wait()
		check.CheckStars(context.Background(), b.row(nightly))
		b.host.answer()
		synctest.Wait()

		assert.Equal(t, []domain.Arrow{
			starred(stable, new(120), now),
			starred(nightly, new(120), now),
		}, []domain.Arrow{b.row(stable), b.row(nightly)})
		assert.Len(t, b.host.asked(), 1)
	})
}

func TestCheckStars_IsRepeatedOnceTheNumberIsOld(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{Namespace: stable, Stars: new(100), StarsCheckedAt: now})
		b.host.stars = new(120)

		b.clock = now.Add(24*time.Hour - time.Second)
		b.open(stable)
		kept := b.row(stable)
		b.clock = now.Add(24 * time.Hour)
		b.open(stable)

		assert.Equal(t, []domain.Arrow{
			starred(stable, new(100), now),
			starred(stable, new(120), now.Add(24*time.Hour)),
		}, []domain.Arrow{kept, b.row(stable)})
		assert.Len(t, b.host.asked(), 1)
	})
}

func TestCheckStars_AnUnansweredRequestKeepsTheOldNumberForADay(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
	}{
		{name: "the host doesn't say"},
		{name: "the host's limit is reached", err: errors.New("provider github.com: rate limited")},
		{name: "no network", err: errors.New("dial tcp: no route to host")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, keepsTheOldNumberAfter(tc.err))
		})
	}
}

func keepsTheOldNumberAfter(
	refusal error,
) func(*testing.T) {
	return func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{
			Namespace:      stable,
			Stars:          new(100),
			StarsCheckedAt: now.Add(-48 * time.Hour),
		})
		b.host.err = refusal

		b.open(stable)
		b.open(stable)

		assert.Equal(t, starred(stable, new(100), now), b.row(stable))
		assert.Len(t, b.host.asked(), 1)
	}
}

func TestCheckStars_AnUnansweredFirstRequestTakesWhatASearchFound(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{Namespace: stable})
		b.host.err = errors.New("no network")
		b.vault.FindStarsResult = new(42)

		b.open(stable)

		assert.Equal(t, starred(stable, new(42), now), b.row(stable))
	})
}

func TestCheckStars_AVersionAddedLaterCausesNoRequest(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		checked := now.Add(-time.Hour)
		b := newBench(
			t,
			arrowcmds.AddArrow{Namespace: stable, Stars: new(100), StarsCheckedAt: checked},
			arrowcmds.AddArrow{Namespace: nightly},
		)

		b.open(nightly)

		assert.Equal(t, starred(nightly, new(100), checked), b.row(nightly))
		assert.Empty(t, b.host.asked())
	})
}

func TestCheckStars_AnArrowOutsideTheLibraryAsksNothing(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{Namespace: stable})
		check := b.check()

		check.CheckStars(context.Background(), domain.Arrow{Namespace: "github.com/u/r@v1"})
		synctest.Wait()

		assert.Empty(t, b.host.asked())
		assert.Equal(t, starred(stable, nil, time.Time{}), b.row(stable))
	})
}

func TestCheckStars_AsksNothingWhenTheRowsCannotBeRead(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{Namespace: stable})
		read := b.row(stable)
		b.rows = append(b.rows, "github.com/u/gone@v1")
		check := b.check()

		check.CheckStars(context.Background(), read)
		synctest.Wait()

		assert.Empty(t, b.host.asked())
	})
}

func TestStopCheckingStars_EndsACheckTheHostHolds(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{Namespace: stable})
		b.host.hold()
		check := b.check()
		check.CheckStars(context.Background(), b.row(stable))
		synctest.Wait()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		check.StopCheckingStars(ctx)
		check.CheckStars(context.Background(), b.row(stable))
		synctest.Wait()

		require.NoError(t, ctx.Err())
		assert.Len(t, b.host.asked(), 1)
		assert.Equal(t, starred(stable, nil, time.Time{}), b.row(stable))
	})
}

func TestCheckStars_AHostThatNeverAnswersCountsAsAsked(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, arrowcmds.AddArrow{Namespace: stable, Stars: new(100)})
		b.host.hold()
		check := b.check()
		answered, unsubscribe, err := b.axArrow.Listen("arrow.stars_checked.*", 1)
		require.NoError(t, err)
		defer unsubscribe()

		check.CheckStars(context.Background(), b.row(stable))
		<-answered

		assert.Equal(t, starred(stable, new(100), now), b.row(stable))
	})
}

func TestKnownStars(
	t *testing.T,
) {
	testCases := []struct {
		name          string
		rows          []arrowcmds.AddArrow
		found         *int
		findErr       error
		wantStars     *int
		wantCheckedAt time.Time
	}{
		{name: "never learned"},
		{name: "a search found it", found: new(42), wantStars: new(42)},
		{name: "the index can't be read", found: new(42), findErr: errors.New("closed")},
		{
			name: "another row of the repository, the one checked last",
			rows: []arrowcmds.AddArrow{
				{Namespace: stable, Stars: new(100), StarsCheckedAt: now.Add(-2 * time.Hour)},
				{Namespace: nightly, Stars: new(120), StarsCheckedAt: now.Add(-time.Hour)},
			},
			found:         new(42),
			wantStars:     new(120),
			wantCheckedAt: now.Add(-time.Hour),
		},
		{
			name:      "a fork's row doesn't count",
			rows:      []arrowcmds.AddArrow{{Namespace: fork, Stars: new(7), StarsCheckedAt: now}},
			found:     new(42),
			wantStars: new(42),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBench(t, tc.rows...)
			b.vault.FindStarsResult = tc.found
			b.vault.FindStarsErr = tc.findErr

			stars, checkedAt := b.check().KnownStars(context.Background(), "github.com/u/r@v9")

			assert.Equal(t, tc.wantStars, stars)
			assert.Equal(t, tc.wantCheckedAt, checkedAt)
			assert.Empty(t, b.host.asked())
		})
	}
}
