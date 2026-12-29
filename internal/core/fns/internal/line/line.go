package line

import (
	"context"
	"slices"
	"sync"
)

type State string

const (
	Waiting State = "waiting"
	Loading State = "loading"
)

type Turn struct {
	Owner    string
	State    State
	Place    int
	Received int64
	Total    *int64
}

type Line interface {
	Take(
		ctx context.Context,
		owner string,
		moved func(),
	) (Seat, error)

	Turns() []Turn
}

type Seat interface {
	Report(
		received int64,
		total *int64,
	)

	Leave()
}

type line struct {
	mu    sync.Mutex
	seats []*seat
}

type seat struct {
	line     *line
	owner    string
	received int64
	total    *int64
	woken    chan struct{}
}

func New() Line {
	return &line{}
}

func (l *line) Take(
	ctx context.Context,
	owner string,
	moved func(),
) (Seat, error) {
	s := &seat{line: l, owner: owner, woken: make(chan struct{}, 1)}
	isFirst := l.join(s)
	for !isFirst {
		moved()
		select {
		case <-s.woken:
			isFirst = l.isFirst(s)
		case <-ctx.Done():
			s.Leave()
			return nil, context.Cause(ctx)
		}
		if isFirst {
			moved()
		}
	}
	return s, nil
}

func (l *line) Turns() []Turn {
	l.mu.Lock()
	defer l.mu.Unlock()
	turns := make([]Turn, len(l.seats))
	for place, s := range l.seats {
		turns[place] = Turn{Owner: s.owner, State: Waiting, Place: place, Received: s.received, Total: s.total}
	}
	if len(turns) > 0 {
		turns[0].State = Loading
	}
	return turns
}

func (l *line) join(
	s *seat,
) (isFirst bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seats = append(l.seats, s)
	return len(l.seats) == 1
}

func (l *line) isFirst(
	s *seat,
) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seats[0] == s
}

func (s *seat) Report(
	received int64,
	total *int64,
) {
	s.line.mu.Lock()
	defer s.line.mu.Unlock()
	s.received, s.total = received, total
}

func (s *seat) Leave() {
	s.line.mu.Lock()
	defer s.line.mu.Unlock()
	place := slices.Index(s.line.seats, s)
	if place < 0 {
		return
	}
	s.line.seats = slices.Delete(s.line.seats, place, place+1)
	for _, behind := range s.line.seats[place:] {
		select {
		case behind.woken <- struct{}{}:
		default:
		}
	}
}
