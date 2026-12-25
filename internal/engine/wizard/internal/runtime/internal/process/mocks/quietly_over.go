package mocks

import "context"

type QuietlyOver struct {
	context.Context
}

func (QuietlyOver) Done() <-chan struct{} {
	return nil
}
