package later

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type Unsettled struct {
	mu   sync.Mutex
	rows map[domain.Namespace]*row

	hasSettled bool
}

func (u *Unsettled) Add(
	ns domain.Namespace,
	cause error,
	again func(
		ctx context.Context,
	),
) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.rows == nil {
		u.rows = map[domain.Namespace]*row{}
	}
	if u.rows[ns] == nil {
		u.rows[ns] = newRow()
	}
	u.rows[ns].add(cause, again)
}

func (u *Unsettled) All() (unsettled []domain.Namespace) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for ns, row := range u.rows {
		if row.cause() == nil && !row.isBeingSettled() {
			continue
		}
		unsettled = append(unsettled, ns)
	}
	slices.Sort(unsettled)
	return unsettled
}

func (u *Unsettled) Settle(
	ctx context.Context,
	ns domain.Namespace,
) error {
	row := u.rowOf(ns)
	if row == nil {
		return nil
	}
	select {
	case row.turn <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("wait until %s is settled: %w", ns, ctx.Err())
	}
	defer func() { <-row.turn }()
	own, work := &turn{}, u.take(row)
	settling := withTurn(context.WithoutCancel(ctx), own)
	for _, again := range work {
		again(settling)
	}
	return u.causeOf(row, own.hasWritten.Load() || u.isSettled(row, len(work)))
}

func (u *Unsettled) isSettled(
	row *row,
	before int,
) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(row.work) < before
}

func (u *Unsettled) TakeSettled() (hasSettled bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	hasSettled, u.hasSettled = u.hasSettled, false
	return hasSettled
}

func (u *Unsettled) Drop(
	ns domain.Namespace,
) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if row := u.rows[ns]; row != nil {
		_ = row.take()
	}
}

func (u *Unsettled) rowOf(
	ns domain.Namespace,
) *row {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.rows[ns]
}

func (u *Unsettled) take(
	row *row,
) []func(
	ctx context.Context,
) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return row.take()
}

func (u *Unsettled) causeOf(
	row *row,
	hasSettled bool,
) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.hasSettled = u.hasSettled || hasSettled
	return row.cause()
}
