package quivers

import (
	"github.com/gin-gonic/gin"

	quiverhandlers "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/collections/handlers"
	apiws "github.com/rabbytesoftware/quiver.core/internal/api/ws"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

func Register(
	rg *gin.RouterGroup,
	svc usecases.CollectionUsecase,
	quiverWS gin.HandlerFunc,
) {
	h := quiverhandlers.New(svc)
	rg.POST("/collection/:ns/follow", h.Follow)
	rg.DELETE("/collection/:ns/follow", h.Unfollow)
	rg.GET("/collection", apiws.Dispatch(h.List, quiverWS))
	rg.GET("/collection/:ns", apiws.Dispatch(h.Get, quiverWS))
	rg.GET("/collection/:ns/manifest", h.GetManifest)
	rg.POST("/collection/:ns/manifest", h.SeedManifest)
	rg.POST("/collection/:ns/manifest/validate", h.ValidateManifest)
}
