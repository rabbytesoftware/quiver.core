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
	settling := withTurn(context.WithoutCancel(ctx))
	for _, again := range u.take(row) {
		again(settling)
	}
	return u.causeOf(row)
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
) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return row.cause()
}
