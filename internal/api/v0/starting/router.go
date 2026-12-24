package starting

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	systemhandlers "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/system/handlers"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

const status = "starting"

func newRouter(
	reason string,
) *gin.Engine {
	router := gin.New()
	router.GET("/v0/health", func(
		c *gin.Context,
	) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": status, "reason": reason})
	})
	router.NoRoute(func(
		c *gin.Context,
	) {
		libs.WriteErr(c, http.StatusServiceUnavailable, "Core is starting: "+reason, "")
	})
	return router
}

func addShutdown(
	router *gin.Engine,
	system usecases.SystemUsecase,
) {
	router.POST("/v0/system/shutdown", systemhandlers.New(nil, nil, system).Shutdown)
}
