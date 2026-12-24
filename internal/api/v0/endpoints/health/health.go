package health

import (
	"github.com/gin-gonic/gin"

	healthhandlers "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/health/handlers"
)

func Register(
	rg *gin.RouterGroup,
	startedBy string,
) {
	rg.GET("/health", healthhandlers.New(startedBy).Check)
}
