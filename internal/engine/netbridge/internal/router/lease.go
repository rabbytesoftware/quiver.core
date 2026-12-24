package router

import (
	"errors"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

type lease struct {
	openUntil  time.Time
	goneBy     time.Time
	askAgainAt time.Time
	toldUntil  time.Time
}

func leftBehind(
	now time.Time,
	asked time.Duration,
) lease {
	return lease{goneBy: now.Add(asked)}
}

func (l lease) granted(
	began time.Time,
	granted time.Duration,
) lease {
	l.openUntil = began.Add(granted)
	l.goneBy = later(l.goneBy, l.openUntil)
	l.askAgainAt = began.Add(granted / 2)
	l.toldUntil = time.Time{}
	return l
}

func (l lease) refused(
	began time.Time,
	asked time.Duration,
	refusal error,
) lease {
	inDoubt := errors.Is(refusal, strategies.ErrInDoubt)
	if inDoubt {
		l.goneBy = later(l.goneBy, began.Add(asked))
	}
	if errors.Is(refusal, strategies.ErrOtherPort) {
		l.openUntil = time.Time{}
	}
	l.askAgainAt = began.Add(asked / 2)
	if l.openUntil.After(began) {
		l.askAgainAt = began.Add(l.openUntil.Sub(began) / 2)
	}
	return l
}

func (l lease) closing(
	now time.Time,
) lease {
	l.openUntil = time.Time{}
	l.askAgainAt = now
	return l
}

func (l lease) notClosed(
	now time.Time,
	asked time.Duration,
) lease {
	l.toldUntil = now.Add(asked)
	return l
}

func later(
	a time.Time,
	b time.Time,
) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
