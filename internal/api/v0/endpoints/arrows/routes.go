package arrows

import (
	"github.com/gin-gonic/gin"

	arrowhandlers "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/arrows/handlers"
	apiws "github.com/rabbytesoftware/quiver.core/internal/api/ws"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

func Register(
	rg *gin.RouterGroup,
	svc usecases.ArrowUsecase,
	arrowWS gin.HandlerFunc,
) {
	h := arrowhandlers.New(svc)
	rg.POST("/arrow/:ns", h.Add)
	rg.PATCH("/arrow/:ns", h.Update)
	rg.DELETE("/arrow/:ns", h.Remove)
	rg.GET("/arrow", apiws.Dispatch(h.List, arrowWS))
	rg.GET("/arrow/:ns", apiws.Dispatch(h.GetDetail, arrowWS))
	rg.GET("/arrow/:ns/manifest", h.GetManifest)
	rg.GET("/arrow/:ns/readme", h.GetReadme)
	rg.GET("/arrow/:ns/dependents", h.GetDependents)
	rg.GET("/arrow/:ns/dependencies", h.GetDependencies)
	rg.GET("/arrow/:ns/channels", h.ListChannels)
	rg.GET("/arrow/:ns/usage", h.MeasureUsage)
	rg.POST("/arrow/:ns/manifest", h.Seed)
	rg.POST("/arrow/:ns/adopt", h.AdoptInstalled)
	rg.POST("/arrow/:ns/switch", h.Switch)
	rg.POST("/arrow/:ns/manifest/validate", h.Validate)
}
