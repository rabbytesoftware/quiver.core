package measuring

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type folders struct {
	started chan domain.Namespace
	answers chan diskusage.Usage
	gates   chan chan diskusage.Usage
	stopped chan error
}

func newFolders() *folders {
	return &folders{
		started: make(chan domain.Namespace, 8),
		answers: make(chan diskusage.Usage),
		gates:   make(chan chan diskusage.Usage, 1),
		stopped: make(chan error, 8),
	}
}

func (f *folders) holdNext() chan<- diskusage.Usage {
	gate := make(chan diskusage.Usage)
	f.gates <- gate
	return gate
}

func (f *folders) gate() <-chan diskusage.Usage {
	select {
	case gate := <-f.gates:
		return gate
	default:
		return f.answers
	}
}

func (f *folders) Usage(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	gate := f.gate()
	f.started <- ns
	select {
	case usage := <-gate:
		return usage, nil
	case <-ctx.Done():
		f.stopped <- ctx.Err()
		return diskusage.Usage{}, ctx.Err()
	}
}
