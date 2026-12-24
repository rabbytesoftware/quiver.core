package jobrunner

import (
	"maps"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type sizes map[domain.Namespace]downloadjob.Size

func (s sizes) of(
	orders []domainRuntime.RunOrder,
) sizes {
	asked := make(sizes, len(orders))
	for _, order := range orders {
		asked[order.Namespace] = s[order.Namespace]
	}
	return asked
}

func (s sizes) with(
	ns domain.Namespace,
	progress downloadjob.Progress,
) sizes {
	updated := maps.Clone(s)
	total := progress.Total
	if total == nil {
		total = s[ns].Total
	}
	updated[ns] = downloadjob.Size{Files: progress.Files, Held: progress.Received, Total: total}
	return updated
}

func (s sizes) progress() downloadjob.Progress {
	summed := downloadjob.Progress{Total: new(int64)}
	for _, size := range s {
		summed.Files += size.Files
		summed.Received += size.Held
		summed.Total = plus(summed.Total, size.Total)
	}
	return summed
}

func plus(
	a *int64,
	b *int64,
) *int64 {
	if a == nil || b == nil {
		return nil
	}
	return new(*a + *b)
}
