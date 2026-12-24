package runtime

import (
	"github.com/gin-gonic/gin"

	runtimehandlers "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/runtime/handlers"
	apiws "github.com/rabbytesoftware/quiver.core/internal/api/ws"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

func Register(
	rg *gin.RouterGroup,
	svc usecases.RuntimeUsecase,
	output usecases.OutputUsecase,
	runtimeWS gin.HandlerFunc,
	outputWS gin.HandlerFunc,
) {
	h := runtimehandlers.New(svc, output)
	rg.POST("/runtime/:ns/:method", h.Execute)
	rg.GET("/runtime", apiws.Dispatch(h.List, runtimeWS))
	rg.GET("/runtime/:ns", apiws.Dispatch(h.Get, runtimeWS))
	rg.GET("/runtime/:ns/output", apiws.Dispatch(h.Output, outputWS))
}
