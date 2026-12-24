package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestOnFirstAnswer_TellsOnceAndNotForAStream(
	t *testing.T,
) {
	gin.SetMode(gin.TestMode)
	told := []string{}
	router := gin.New()
	router.Use(OnFirstAnswer(func() { told = append(told, "told") }))
	router.GET("/health", func(
		c *gin.Context,
	) {
		told = append(told, "handled")
		c.Status(http.StatusOK)
	})
	stream := httptest.NewRequest(http.MethodGet, "/health", nil)
	stream.Header.Set("Connection", "upgrade")
	stream.Header.Set("Upgrade", "websocket")

	router.ServeHTTP(httptest.NewRecorder(), stream)
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))

	assert.Equal(t, []string{"handled", "handled", "told", "handled"}, told)
}
