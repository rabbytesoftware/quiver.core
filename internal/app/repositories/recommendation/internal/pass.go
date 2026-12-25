package recommendationinternal

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

type pass struct {
	refresher *refresher
	busy      map[string]time.Duration
	replaced  int
	errs      []error
}

func (p *pass) take(
	ctx context.Context,
	shelf Shelf,
) {
	if ctx.Err() != nil || shelf.asksOneOf(p.busy) {
		return
	}
	isReplaced, err := p.refresher.refreshShelf(ctx, shelf, p.busy)
	p.errs = append(p.errs, err)
	if isReplaced {
		p.replaced++
	}
}

func (p *pass) outcome(
	ctx context.Context,
) error {
	errs := p.errs
	if err := ctx.Err(); err != nil {
		errs = append(errs, fmt.Errorf("recommendation: refresh: %w", err))
	}
	if len(p.busy) > 0 {
		errs = append(errs, &HostsBusyError{RetryAfter: slices.Max(slices.Collect(maps.Values(p.busy)))})
	}
	return errors.Join(errs...)
}
