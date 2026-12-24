package process

import (
	"context"
)

type quietlyOver struct {
	context.Context
}

func (quietlyOver) Done() <-chan struct{} {
	return nil
}
