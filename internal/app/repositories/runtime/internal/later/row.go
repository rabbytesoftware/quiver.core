package later

import (
	"context"
	"errors"
)

type row struct {
	turn   chan struct{}
	causes []error
	work   []func(
		ctx context.Context,
	)
}

func newRow() *row {
	return &row{turn: make(chan struct{}, 1)}
}

func (r *row) add(
	cause error,
	again func(
		ctx context.Context,
	),
) {
	r.causes = append(r.causes, cause)
	r.work = append(r.work, again)
}

func (r *row) take() []func(
	ctx context.Context,
) {
	work := r.work
	r.causes, r.work = nil, nil
	return work
}

func (r *row) isBeingSettled() bool {
	return len(r.turn) > 0
}

func (r *row) cause() error {
	return errors.Join(r.causes...)
}
