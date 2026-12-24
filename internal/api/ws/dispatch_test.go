package ws_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/ws"
)

func TestDispatch_TheUpgradeHeaderChooses(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		upgrade string
		want    int
	}{
		{"a plain request", "", http.StatusOK},
		{"another protocol", "h2c", http.StatusOK},
		{"a websocket", "WebSocket", http.StatusAccepted},
	}
	rest := func(c *gin.Context) { c.Status(http.StatusOK) }
	live := func(c *gin.Context) { c.Status(http.StatusAccepted) }
	router := gin.New()
	router.GET("/test", ws.Dispatch(rest, live))
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			req.Header.Set("Upgrade", tc.upgrade)
			answer := httptest.NewRecorder()

			router.ServeHTTP(answer, req)

			assert.Equal(t, tc.want, answer.Code)
		})
	}
}
