package line

import (
	"context"
	"errors"
	"slices"
	"sync"
)

type State string

const (
	Waiting State = "waiting"
	Loading State = "loading"
	Paused  State = "paused"
)

var (
	ErrNotInLine = errors.New("nothing of this owner is in the line")
	ErrCancelled = errors.New("the download was cancelled")
	ErrOvertaken = errors.New("another download has the turn now")
)

type Turn struct {
	State    State
	Place    int
	Received int64
	Total    *int64
}

type Change struct {
	Paused *bool
	Place  *int
}

type Control interface {
	TurnOf(
		owner string,
	) (turn Turn, isInLine bool)

	Change(
		owner string,
		change Change,
	) error

	Cancel(
		owner string,
	) error
}

type Line interface {
	Control

	Join(
		owner string,
	) Seat
}

type Seat interface {
	Wait(
		ctx context.Context,
		moved func(),
	) (context.Context, error)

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
	isPaused bool
	received int64
	total    *int64
	woken    chan struct{}
	end      context.CancelCauseFunc
}

func New() Line {
	return &line{}
}

func (l *line) Join(
	owner string,
) Seat {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := &seat{line: l, owner: owner, woken: make(chan struct{}, 1)}
	l.seats = append(l.seats, s)
	l.settle()
	return s
}

func (l *line) TurnOf(
	owner string,
) (turn Turn, isInLine bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	place := l.placeOf(owner)
	if place < 0 {
		return Turn{}, false
	}
	s := l.seats[place]
	return Turn{State: s.state(), Place: place, Received: s.received, Total: s.total}, true
}

func (l *line) Change(
	owner string,
	change Change,
) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	place := l.placeOf(owner)
	if place < 0 {
		return ErrNotInLine
	}
	s := l.seats[place]
	if change.Paused != nil {
		s.isPaused = *change.Paused
	}
	if change.Place != nil {
		l.seats = slices.Delete(l.seats, place, place+1)
		l.seats = slices.Insert(l.seats, max(0, min(*change.Place, len(l.seats))), s)
	}
	l.settle()
	return nil
}

func (l *line) Cancel(
	owner string,
) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	place := l.placeOf(owner)
	if place < 0 {
		return ErrNotInLine
	}
	l.remove(l.seats[place], ErrCancelled)
	return nil
}

func (l *line) placeOf(
	owner string,
) int {
	return slices.IndexFunc(l.seats, func(
		s *seat,
	) bool {
		return s.owner == owner
	})
}

func (l *line) remove(
	s *seat,
	cause error,
) {
	place := slices.Index(l.seats, s)
	if place < 0 {
		return
	}
	l.seats = slices.Delete(l.seats, place, place+1)
	s.stop(cause)
	s.wake()
	l.settle()
}

func (l *line) settle() {
	next := slices.IndexFunc(l.seats, func(
		s *seat,
	) bool {
		return !s.isPaused
	})
	if next > 0 {
		first := l.seats[next]
		l.seats = slices.Insert(slices.Delete(l.seats, next, next+1), 0, first)
	}
	for _, s := range l.seats {
		if s.state() != Loading {
			s.stop(ErrOvertaken)
		}
		s.wake()
	}
}

func (s *seat) state() State {
	if s.isPaused {
		return Paused
	}
	if s.line.seats[0] == s {
		return Loading
	}
	return Waiting
}

func (s *seat) stop(
	cause error,
) {
	if s.end == nil {
		return
	}
	s.end(cause)
	s.end = nil
}

func (s *seat) wake() {
	select {
	case s.woken <- struct{}{}:
	default:
	}
}

func (s *seat) hear() {
	select {
	case <-s.woken:
	default:
	}
}

func (s *seat) Wait(
	ctx context.Context,
	moved func(),
) (context.Context, error) {
	for hasWaited := false; ; hasWaited = true {
		turn, err := s.begin(ctx)
		if err != nil {
			return nil, err
		}
		if turn == nil || hasWaited {
			moved()
		}
		if turn != nil {
			return turn, nil
		}
		select {
		case <-s.woken:
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
}

func (s *seat) begin(
	ctx context.Context,
) (context.Context, error) {
	s.line.mu.Lock()
	defer s.line.mu.Unlock()
	if !slices.Contains(s.line.seats, s) {
		return nil, ErrCancelled
	}
	s.hear()
	if s.state() != Loading {
		return nil, nil
	}
	turn, end := context.WithCancelCause(ctx)
	s.end = end
	return turn, nil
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
	s.line.remove(s, context.Canceled)
}
