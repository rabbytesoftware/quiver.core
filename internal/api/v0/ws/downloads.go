package ws

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	apiws "github.com/rabbytesoftware/quiver.core/internal/api/ws"
	apphub "github.com/rabbytesoftware/quiver.core/internal/app/hub"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

func downloadsDef(
	downloads usecases.DownloadUsecase,
) apiws.StreamDef[apphub.DownloadEvent] {
	def := apiws.StreamDef[apphub.DownloadEvent]{
		Overflow:  apiws.OverflowDisconnect,
		Namespace: func(apphub.DownloadEvent) string { return "" },
		Serialize: serializeDownload,
	}
	if downloads != nil {
		def.Replay = func(string) []apphub.DownloadEvent { return currentQueue(downloads) }
	}
	return def
}

func serializeDownload(
	e apphub.DownloadEvent,
) ([]byte, error) {
	if e.Progress != nil {
		return json.Marshal(download.ProgressDTOFrom(e.JobID, *e.Progress))
	}
	return json.Marshal(download.QueueEventDTOFrom(e.Queue))
}

func currentQueue(
	downloads usecases.DownloadUsecase,
) []apphub.DownloadEvent {
	queue, err := downloads.Queue(context.Background())
	if err != nil {
		slog.Error("ws: read the download queue for a new subscriber", "err", err)
		return nil
	}
	return []apphub.DownloadEvent{{Queue: queue}}
}
