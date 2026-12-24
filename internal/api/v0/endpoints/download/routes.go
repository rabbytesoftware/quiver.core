package download

import (
	"github.com/gin-gonic/gin"

	downloadhandlers "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/download/handlers"
	apiws "github.com/rabbytesoftware/quiver.core/internal/api/ws"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

func Register(
	rg *gin.RouterGroup,
	svc usecases.DownloadUsecase,
	downloadsWS gin.HandlerFunc,
) {
	h := downloadhandlers.New(svc)
	rg.GET("/download", apiws.Dispatch(h.Queue, downloadsWS))
	rg.DELETE("/download", h.ClearFinished)
	rg.DELETE("/download/:job", h.Cancel)
	rg.POST("/download/:job/pause", h.Pause)
	rg.POST("/download/:job/resume", h.Resume)
	rg.POST("/download/:job/move", h.Move)
}
