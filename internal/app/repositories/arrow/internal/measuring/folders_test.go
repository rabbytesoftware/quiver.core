package measuring

import (
	"context"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

type folders struct {
	started chan domain.Namespace
	answers chan diskusage.Usage
	stopped chan error
}

func newFolders() *folders {
	return &folders{
		started: make(chan domain.Namespace, 8),
		answers: make(chan diskusage.Usage),
		stopped: make(chan error, 8),
	}
}

func (f *folders) Usage(
	ctx context.Context,
	ns domain.Namespace,
) (diskusage.Usage, error) {
	f.started <- ns
	select {
	case usage := <-f.answers:
		return usage, nil
	case <-ctx.Done():
		f.stopped <- ctx.Err()
		return diskusage.Usage{}, ctx.Err()
	}
}
