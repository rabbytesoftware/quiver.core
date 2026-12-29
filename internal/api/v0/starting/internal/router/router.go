package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/health"
	systemhandlers "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/system/handlers"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

const status = "starting"

func New(
	reason func() string,
) http.Handler {
	return newRouter(reason, "")
}

func NewLocal(
	reason func() string,
	startedBy string,
	system usecases.SystemUsecase,
) http.Handler {
	router := newRouter(reason, startedBy)
	router.POST("/v0/system/shutdown", systemhandlers.New(nil, nil, system).Shutdown)
	return router
}

func newRouter(
	reason func() string,
	startedBy string,
) *gin.Engine {
	router := gin.New()
	router.GET("/v0/health", func(
		c *gin.Context,
	) {
		c.JSON(http.StatusServiceUnavailable, health.DTO{Status: status, Reason: reason(), StartedBy: startedBy})
	})
	router.NoRoute(func(
		c *gin.Context,
	) {
		libs.WriteErr(c, http.StatusServiceUnavailable, "Core is starting: "+reason(), "")
	})
	return router
}
