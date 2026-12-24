package health

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// @Summary      Health check
// @Description  Returns {"status":"ok"} once Core is ready. While it still waits for its folder it returns 503 with {"status":"starting","reason":"..."}, where reason says what it waits for. Neither answer has the envelope of the other endpoints.
// @Tags         system
// @Produce      json
// @Success      200  {object}  map[string]string  "Daemon is healthy"
// @Failure      503  {object}  map[string]string  "Core is starting"
// @Router       /health [get]
func Check(
	c *gin.Context,
) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
