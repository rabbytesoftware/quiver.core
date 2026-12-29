package health

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/health"
)

const ready = "ok"

type Handlers struct {
	startedBy string
}

func New(
	startedBy string,
) *Handlers {
	return &Handlers{startedBy: startedBy}
}

// @Summary      Health check
// @Description  Returns {"status":"ok"} once Core is ready. From the moment Core answers at all until then it returns 503 with {"status":"starting","reason":"..."}, where reason says what it waits for. On the local socket both answers also carry started_by, the id the program that started Core gave it, when it gave one. Neither answer has the envelope of the other endpoints.
// @Tags         system
// @Produce      json
// @Success      200  {object}  health.DTO  "Core is ready"
// @Failure      503  {object}  health.DTO  "Core is starting"
// @Router       /health [get]
func (h *Handlers) Check(
	c *gin.Context,
) {
	c.JSON(http.StatusOK, health.DTO{Status: ready, StartedBy: h.startedBy})
}
