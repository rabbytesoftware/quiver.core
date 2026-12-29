package versioncheck_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/versioncheck"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const (
	stable  = domain.Namespace("github.com/u/r@stable")
	nightly = domain.Namespace("github.com/u/r@nightly")
)

var now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

type starHost struct {
	mocks.Manifold
	stars      *int
	err        error
	asked      chan domain.Namespace
	unanswered func()
	asking     func(ctx context.Context)
}

func (h *starHost) RepoMetadata(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RepoMetadata, error) {
	if h.asking != nil {
		h.asking(ctx)
	}
	h.asked <- ns
	if h.unanswered != nil {
		h.unanswered()
		<-ctx.Done()
		return domain.RepoMetadata{}, ctx.Err()
	}
	return domain.RepoMetadata{Stars: h.stars}, h.err
}

type starBench struct {
	t       *testing.T
	axArrow asynx.Asynx[domain.Arrow]
	rows    []domain.Namespace
	host    *starHost
	found   *int
	clock   time.Time
}

func newStarBench(
	t *testing.T,
	rows ...arrowcmds.AddArrow,
) *starBench {
	t.Helper()
	b := &starBench{t: t, axArrow: newTestAsynxArrow(t), clock: now}
	b.host = &starHost{asked: make(chan domain.Namespace, 100)}
	for _, row := range rows {
		_, err := b.axArrow.SendWait(context.Background(), row)
		require.NoError(t, err)
		b.rows = append(b.rows, row.Namespace)
	}
	return b
}

func (b *starBench) row(
	ns domain.Namespace,
) domain.Arrow {
	b.t.Helper()
	arrow, err := b.axArrow.Get(context.Background(), ns.String())
	require.NoError(b.t, err)
	return arrow
}

func (b *starBench) all(
	_ context.Context,
	_ domain.Namespace,
) ([]domain.Arrow, error) {
	rows := make([]domain.Arrow, 0, len(b.rows))
	for _, ns := range b.rows {
		rows = append(rows, b.row(ns))
	}
	return rows, nil
}

func (b *starBench) known(
	_ context.Context,
	_ domain.Namespace,
) (*int, time.Time) {
	rows, _ := b.all(context.Background(), "")
	latest := domain.Arrow{Stars: b.found}
	for _, row := range rows {
		if !row.StarsCheckedAt.After(latest.StarsCheckedAt) {
			continue
		}
		latest = row
	}
	return latest.Stars, latest.StarsCheckedAt
}

func (b *starBench) store() *arrowStoreMocks.MockCQRS {
	return &arrowStoreMocks.MockCQRS{ListRepositoryFn: b.all, KnownStarsFn: b.known}
}

func (b *starBench) over(
	r *arrowStoreMocks.MockCQRS,
) versioncheck.VersionCheck {
	badge := versioncheck.NewBadge(b.axArrow, nil)
	advancer := advance.New(r, b.axArrow, nil, nil, nil, badge.Sync)
	return versioncheck.New(r, b.axArrow, advancer, badge, b.host, func() time.Time { return b.clock })
}

func (b *starBench) check(
	ns domain.Namespace,
) {
	b.t.Helper()
	b.over(withInstalled(b.store(), ns)).CheckInstalledVersions(context.Background())
}

func (b *starBench) requests() []domain.Namespace {
	var asked []domain.Namespace
	for range len(b.host.asked) {
		asked = append(asked, <-b.host.asked)
	}
	return asked
}

func starred(
	ns domain.Namespace,
	stars *int,
	checkedAt time.Time,
) domain.Arrow {
	return domain.Arrow{Namespace: ns, Stars: stars, StarsCheckedAt: checkedAt}
}

func TestCheckStars_OneRequestServesEveryRowOfTheRepository(
	t *testing.T,
) {
	b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable}, arrowcmds.AddArrow{Namespace: nightly})
	b.host.stars = new(120)

	b.check(stable)
	b.check(nightly)
	b.check(stable)

	assert.Equal(t, []domain.Arrow{
		starred(stable, new(120), now),
		starred(nightly, new(120), now),
	}, []domain.Arrow{b.row(stable), b.row(nightly)})
	assert.Equal(t, []domain.Namespace{"github.com/u/r"}, b.requests())
}

func TestCheckStars_IsRepeatedOnceTheNumberIsOld(
	t *testing.T,
) {
	b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable, Stars: new(100), StarsCheckedAt: now})
	b.host.stars = new(120)

	b.clock = now.Add(24*time.Hour - time.Second)
	b.check(stable)
	kept, early := b.row(stable), b.requests()
	b.clock = now.Add(24 * time.Hour)
	b.check(stable)

	assert.Equal(t, []domain.Arrow{
		starred(stable, new(100), now),
		starred(stable, new(120), now.Add(24*time.Hour)),
	}, []domain.Arrow{kept, b.row(stable)})
	assert.Empty(t, early)
	assert.Len(t, b.requests(), 1)
}

func TestCheckStars_WithoutANumber(
	t *testing.T,
) {
	before := now.Add(-48 * time.Hour)
	testCases := []struct {
		name  string
		err   error
		known *int
		found *int
		want  domain.Arrow
		asked int
	}{
		{name: "the host doesn't say", known: new(100), want: starred(stable, new(100), now), asked: 1},
		{name: "no network", err: errors.New("no route to host"), known: new(100), want: starred(stable, new(100), now), asked: 1},
		{name: "a limit without a time", err: &provider.RateLimitedError{}, known: new(100), want: starred(stable, new(100), now), asked: 1},
		{name: "a limit with a time is asked again after it", err: &provider.RateLimitedError{RetryAfter: time.Hour}, known: new(100), want: starred(stable, new(100), before), asked: 2},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable, Stars: tc.known, StarsCheckedAt: before})
			b.host.err = tc.err

			b.check(stable)
			b.check(stable)

			assert.Equal(t, tc.want, b.row(stable))
			assert.Len(t, b.requests(), tc.asked)
		})
	}
}

func TestCheckStars_AnUnansweredFirstRequestTakesWhatASearchFound(
	t *testing.T,
) {
	b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable})
	b.host.err, b.found = errors.New("no network"), new(42)

	b.check(stable)

	assert.Equal(t, starred(stable, new(42), now), b.row(stable))
}

func TestCheckStars_ARowAddedLaterCausesNoRequest(
	t *testing.T,
) {
	checked := now.Add(-time.Hour)
	b := newStarBench(
		t,
		arrowcmds.AddArrow{Namespace: stable, Stars: new(100), StarsCheckedAt: checked},
		arrowcmds.AddArrow{Namespace: nightly},
	)

	b.check(nightly)

	assert.Equal(t, starred(nightly, new(100), checked), b.row(nightly))
	assert.Empty(t, b.requests())
}

func TestCheckStars_WithoutRows_AsksNothing(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
	}{
		{name: "the arrow is gone"},
		{name: "the rows can't be read", err: errors.New("closed")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable})
			r := withInstalled(b.store(), stable)
			r.ListRepositoryFn = noRows(tc.err)

			b.over(r).CheckInstalledVersions(context.Background())

			assert.Empty(t, b.requests())
			assert.Equal(t, starred(stable, nil, time.Time{}), b.row(stable))
		})
	}
}

func TestCheckStars_AHostThatNeverAnswers(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		leave func(
			ctx context.Context,
		) (context.Context, context.CancelFunc)
		want time.Time
	}{
		{name: "counts as asked once the time is up", leave: timeIsUp, want: now},
		{name: "is asked again after a shutdown", leave: context.WithCancel},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable})
			ctx, leave := tc.leave(context.Background())
			b.host.unanswered = leave
			r := withInstalled(b.store(), stable)

			b.over(r).CheckInstalledVersions(ctx)

			assert.Equal(t, starred(stable, nil, tc.want), b.row(stable))
			assert.Len(t, b.requests(), 1)
		})
	}
}

func TestCheckStars_HaveATimeOfTheirOwn(
	t *testing.T,
) {
	b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable})
	r := withInstalled(b.store(), stable)
	var forTheRefs context.Context
	r.CheckDriftFn = func(
		ctx context.Context,
		_ domain.Arrow,
	) (*domain.Available, bool) {
		forTheRefs = ctx
		return nil, false
	}
	var isBounded, isOpen, areTheRefsOver bool
	b.host.asking = func(ctx context.Context) {
		_, isBounded = ctx.Deadline()
		isOpen, areTheRefsOver = ctx.Err() == nil, forTheRefs.Err() != nil
	}

	b.over(r).CheckInstalledVersions(context.Background())

	assert.True(t, isBounded)
	assert.True(t, isOpen)
	assert.True(t, areTheRefsOver)
}

type expiring struct {
	context.Context
	over chan struct{}
}

func (e *expiring) Done() <-chan struct{} {
	return e.over
}

func (e *expiring) Err() error {
	select {
	case <-e.over:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func timeIsUp(
	ctx context.Context,
) (context.Context, context.CancelFunc) {
	e := &expiring{Context: ctx, over: make(chan struct{})}
	return e, func() { close(e.over) }
}

func noRows(
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) ([]domain.Arrow, error) {
	return func(
		context.Context,
		domain.Namespace,
	) ([]domain.Arrow, error) {
		return nil, err
	}
}

func TestCheckStale_AsksForTheStarsBehindThePage(
	t *testing.T,
) {
	b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable})
	b.host.stars, b.host.asked = new(120), make(chan domain.Namespace)
	recorded := make(chan domain.Arrow, 1)
	_, err := b.axArrow.Subscribe(asynx.Topic("arrow.stars_checked.*"), func(
		_ context.Context,
		evt asynxModels.Event[domain.Arrow],
	) {
		recorded <- evt.Aggregate
	})
	require.NoError(t, err)
	r := b.store()
	r.NeedsVersionCheckFn = claimed

	b.over(r).CheckStale(context.Background(), b.row(stable), time.Time{})
	<-b.host.asked

	assert.Equal(t, starred(stable, new(120), now), <-recorded)
}

func TestCheckStale_AnArrowOutsideTheLibraryAsksNothing(
	t *testing.T,
) {
	b := newStarBench(t)

	b.over(b.store()).CheckStale(context.Background(), domain.Arrow{Namespace: stable}, time.Time{})

	assert.Empty(t, b.requests())
}

func claimed(
	context.Context,
	domain.Namespace,
	time.Time,
) (bool, error) {
	return true, nil
}

func TestStopChecking_EndsACheckTheHostHoldsAndStartsNoOther(
	t *testing.T,
) {
	b := newStarBench(t, arrowcmds.AddArrow{Namespace: stable})
	asked := make(chan struct{})
	b.host.unanswered = func() { close(asked) }
	check := b.over(b.store())
	check.CheckVersionNow(context.Background(), stable)
	<-asked

	check.StopChecking(context.Background())
	check.CheckVersionNow(context.Background(), stable)
	check.StopChecking(context.Background())

	assert.Equal(t, []domain.Namespace{"github.com/u/r"}, b.requests())
	assert.Equal(t, starred(stable, nil, time.Time{}), b.row(stable))
}
