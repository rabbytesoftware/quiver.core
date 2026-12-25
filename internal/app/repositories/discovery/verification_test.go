package discovery

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	manifoldresolver "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
)

func TestVerification_Offer(
	t *testing.T,
) {
	const wait = time.Minute
	left, leave := context.WithCancel(context.Background())
	leave()
	testCases := []struct {
		name  string
		ctx   context.Context
		goal  int
		err   error
		asked int
		want  tally
	}{
		{name: "all without a goal", ctx: context.Background(), asked: 3, want: tally{verified: 3, waits: map[string]time.Duration{}}},
		{name: "until the goal", ctx: context.Background(), goal: 2, asked: 2, want: tally{verified: 2, waits: map[string]time.Duration{}}},
		{name: "a failure ends nothing", ctx: context.Background(), err: errors.New("broken"), asked: 3, want: tally{skipped: 3, waits: map[string]time.Duration{}}},
		{name: "a busy host once", ctx: context.Background(), err: &manifoldresolver.HostBusyError{RetryAfter: wait}, asked: 1, want: tally{skipped: 3, waits: map[string]time.Duration{"github.com": wait}}},
		{name: "nobody waits any more", ctx: left, want: tally{waits: map[string]time.Duration{}}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			asked := 0
			v := newVerification(countingVerify(&asked, tc.err), newStream(nil, everyArrow), 1, tc.goal)

			offerThree(tc.ctx, v)

			assert.Equal(t, tc.want, v.wait())
			assert.Equal(t, tc.asked, asked)
		})
	}
}

func offerThree(
	ctx context.Context,
	v *verification,
) {
	for _, ns := range []domain.Namespace{"github.com/u/a", "github.com/u/b", "github.com/u/c"} {
		v.offer(ctx, provider.Candidate{Namespace: ns})
	}
}

func countingVerify(
	asked *int,
	err error,
) func(
	ctx context.Context,
	candidate provider.Candidate,
	stream *stream,
) error {
	return func(
		context.Context,
		provider.Candidate,
		*stream,
	) error {
		*asked++
		return err
	}
}
