package ended

import (
	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func Listen(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) (told <-chan domainRuntime.ArrowRuntime, stop func(), err error) {
	finished, stopFinished, err := axRuntime.Listen("runtime.ended."+ns.String(), 1)
	if err != nil {
		return nil, nil, err
	}
	recovered, stopRecovered, err := axRuntime.Listen("runtime.recovered."+ns.String(), 1)
	if err != nil {
		stopFinished()
		return nil, nil, err
	}

	first := make(chan domainRuntime.ArrowRuntime, 1)
	go passOn(finished, recovered, first)
	return first, func() {
		stopFinished()
		stopRecovered()
	}, nil
}

func passOn(
	finished <-chan asynxModels.Event[domainRuntime.ArrowRuntime],
	recovered <-chan asynxModels.Event[domainRuntime.ArrowRuntime],
	first chan<- domainRuntime.ArrowRuntime,
) {
	event, open := asynxModels.Event[domainRuntime.ArrowRuntime]{}, false
	select {
	case event, open = <-finished:
	case event, open = <-recovered:
	}
	if open {
		first <- event.Aggregate
	}
}
