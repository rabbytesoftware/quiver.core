package stars_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/hosts"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/stars"
)

type starHost struct {
	hosts.Host
	stars      *int
	err        error
	unanswered func()
	asked      []domain.Namespace
}

func (h *starHost) lookup(
	ns domain.Namespace,
) (hosts.Host, bool) {
	return h, ns.Domain() == "github.com"
}

func (h *starHost) RepoMetadata(
	ctx context.Context,
	ns domain.Namespace,
) (domain.RepoMetadata, error) {
	h.asked = append(h.asked, ns)
	if h.unanswered != nil {
		h.unanswered()
		<-ctx.Done()
		return domain.RepoMetadata{}, ctx.Err()
	}
	return domain.RepoMetadata{Stars: h.stars}, h.err
}

func TestStars(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/u/r@stable")
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	old := now.Add(-24 * time.Hour)
	busy := &resolver.HostBusyError{RetryAfter: time.Hour}
	testCases := []struct {
		name      string
		ns        domain.Namespace
		host      *starHost
		checkedAt time.Time
		stars     *int
		askedAt   time.Time
		err       error
		asked     []domain.Namespace
	}{
		{name: "a number that isn't old yet", ns: ns, host: &starHost{stars: new(120)}, checkedAt: old.Add(time.Second), stars: new(100), askedAt: old.Add(time.Second)},
		{name: "an old one", ns: ns, host: &starHost{stars: new(120)}, checkedAt: old, stars: new(120), askedAt: now, asked: []domain.Namespace{"github.com/u/r"}},
		{name: "the host doesn't say", ns: ns, host: &starHost{}, checkedAt: old, stars: new(100), askedAt: now, asked: []domain.Namespace{"github.com/u/r"}},
		{name: "no network", ns: ns, host: &starHost{err: errors.New("no route to host")}, checkedAt: old, stars: new(100), askedAt: now, asked: []domain.Namespace{"github.com/u/r"}},
		{name: "a limit without a time", ns: ns, host: &starHost{err: &resolver.HostBusyError{}}, checkedAt: old, stars: new(100), askedAt: now, asked: []domain.Namespace{"github.com/u/r"}},
		{name: "a limit with a time", ns: ns, host: &starHost{err: busy}, checkedAt: old, stars: new(100), askedAt: old, err: busy, asked: []domain.Namespace{"github.com/u/r"}},
		{name: "no host serves it", ns: "example.org/u/r", host: &starHost{}, checkedAt: old, stars: new(100), askedAt: now},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			clock := func() time.Time { return now }

			got, askedAt, err := stars.Of(context.Background(), tc.host.lookup, clock, tc.ns, new(100), tc.checkedAt)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.stars, got)
			assert.Equal(t, tc.askedAt, askedAt)
			assert.Equal(t, tc.asked, tc.host.asked)
		})
	}
}

func TestStars_AHostThatNeverAnswers(
	t *testing.T,
) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	testCases := []struct {
		name  string
		leave func(
			ctx context.Context,
		) (context.Context, context.CancelFunc)
		askedAt time.Time
		err     error
	}{
		{name: "counts as asked once the time is up", leave: timeIsUp, askedAt: now},
		{name: "is asked again after a shutdown", leave: context.WithCancel, err: context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			ctx, leave := tc.leave(context.Background())
			host := &starHost{unanswered: leave}
			clock := func() time.Time { return now }

			_, askedAt, err := stars.Of(ctx, host.lookup, clock, "github.com/u/r@stable", nil, time.Time{})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.askedAt, askedAt)
		})
	}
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
