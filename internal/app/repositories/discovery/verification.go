package discovery

import (
	"context"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/engine/provider"
)

type verification struct {
	verify func(
		ctx context.Context,
		candidate provider.Candidate,
		stream *stream,
	) error
	stream  *stream
	slots   chan struct{}
	goal    int
	counted *counters
	running sync.WaitGroup
}

func newVerification(
	verify func(
		ctx context.Context,
		candidate provider.Candidate,
		stream *stream,
	) error,
	emit func(Result),
	atOnce int,
	goal int,
) *verification {
	return &verification{
		verify:  verify,
		stream:  newStream(emit),
		slots:   make(chan struct{}, atOnce),
		goal:    goal,
		counted: newCounters(),
	}
}

func (v *verification) offer(
	ctx context.Context,
	candidate provider.Candidate,
) {
	if v.counted.reached(v.goal) || !acquire(ctx, v.slots) {
		return
	}
	if v.counted.reached(v.goal) || v.counted.skipIfBusy(candidate.Namespace.Domain()) {
		<-v.slots
		return
	}
	v.running.Go(func() { v.run(ctx, candidate) })
}

func (v *verification) run(
	ctx context.Context,
	candidate provider.Candidate,
) {
	defer func() { <-v.slots }()
	v.counted.add(candidate.Namespace.Domain(), v.verify(ctx, candidate, v.stream))
}

func (v *verification) wait() tally {
	v.running.Wait()
	return v.counted.read()
}
