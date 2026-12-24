package downloads

import (
	"strings"

	"github.com/gin-gonic/gin"

	downloadhandlers "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/downloads/handlers"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

func Register(
	rg *gin.RouterGroup,
	svc usecases.DownloadUsecase,
	downloadsWS gin.HandlerFunc,
) {
	h := downloadhandlers.New(svc)
	rg.GET("/download", dispatch(h.Queue, downloadsWS))
	rg.DELETE("/download", h.ClearFinished)
	rg.DELETE("/download/:job", h.Cancel)
	rg.POST("/download/:job/pause", h.Pause)
	rg.POST("/download/:job/resume", h.Resume)
	rg.POST("/download/:job/move", h.Move)
}

func dispatch(
	rest gin.HandlerFunc,
	live gin.HandlerFunc,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		asked(c, rest, live)(c)
	}
}

func asked(
	c *gin.Context,
	rest gin.HandlerFunc,
	live gin.HandlerFunc,
) gin.HandlerFunc {
	if strings.EqualFold(c.GetHeader("Upgrade"), "websocket") {
		return live
	}
	return rest
}
