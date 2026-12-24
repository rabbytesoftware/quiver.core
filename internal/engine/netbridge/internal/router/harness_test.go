package router_test

import (
	"context"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/engine/netbridge/internal/strategies"
)

type clock struct {
	at time.Time
}

func newClock() *clock {
	return &clock{at: time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC)}
}

func (c *clock) now() time.Time {
	return c.at
}

func (c *clock) pass(
	d time.Duration,
) {
	c.at = c.at.Add(d)
}

func found(
	known ...strategies.Strategy,
) func(context.Context) []strategies.Strategy {
	return func(context.Context) []strategies.Strategy { return known }
}

func inTurn(
	answers ...[]strategies.Strategy,
) func(context.Context) []strategies.Strategy {
	return func(context.Context) []strategies.Strategy {
		answer := answers[0]
		answers = answers[1:]
		return answer
	}
}
