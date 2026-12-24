package runtimeinternal

import (
	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func ListenEnded(
	axRuntime asynx.Asynx[domainRuntime.ArrowRuntime],
	ns domain.Namespace,
) (told <-chan domainRuntime.ArrowRuntime, stop func(), err error) {
	ended, stopEnded, err := axRuntime.Listen("runtime.ended."+ns.String(), 1)
	if err != nil {
		return nil, nil, err
	}
	recovered, stopRecovered, err := axRuntime.Listen("runtime.recovered."+ns.String(), 1)
	if err != nil {
		stopEnded()
		return nil, nil, err
	}

	first := make(chan domainRuntime.ArrowRuntime, 1)
	go passOn(ended, recovered, first)
	return first, func() {
		stopEnded()
		stopRecovered()
	}, nil
}

func passOn(
	ended <-chan asynxModels.Event[domainRuntime.ArrowRuntime],
	recovered <-chan asynxModels.Event[domainRuntime.ArrowRuntime],
	first chan<- domainRuntime.ArrowRuntime,
) {
	event, open := asynxModels.Event[domainRuntime.ArrowRuntime]{}, false
	select {
	case event, open = <-ended:
	case event, open = <-recovered:
	}
	if open {
		first <- event.Aggregate
	}
}
