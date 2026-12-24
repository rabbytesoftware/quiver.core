package downloads_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/downloads"
)

func TestMain(
	m *testing.M,
) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

func TestRegister_EveryRouteOfTheQueue(
	t *testing.T,
) {
	testCases := []struct {
		method  string
		path    string
		body    string
		upgrade string
		status  int
		calls   []string
	}{
		{http.MethodGet, "/download", "", "", http.StatusOK, nil},
		{http.MethodGet, "/download", "", "WebSocket", http.StatusSwitchingProtocols, nil},
		{http.MethodDelete, "/download", "", "", http.StatusOK, []string{"clear finished"}},
		{http.MethodDelete, "/download/a", "", "", http.StatusOK, []string{"cancel a"}},
		{http.MethodPost, "/download/a/pause", "", "", http.StatusOK, []string{"pause a"}},
		{http.MethodPost, "/download/a/resume", "", "", http.StatusOK, []string{"resume a"}},
		{http.MethodPost, "/download/a/move", `{"position":0}`, "", http.StatusOK, []string{"move a 0"}},
	}
	for _, tc := range testCases {
		t.Run(tc.method+" "+tc.path+tc.upgrade, func(t *testing.T) {
			svc := &mocks.DownloadService{}
			router := gin.New()
			live := func(c *gin.Context) { c.Status(http.StatusSwitchingProtocols) }
			downloads.Register(router.Group(""), svc, live)
			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			request.Header.Set("Upgrade", tc.upgrade)
			answer := httptest.NewRecorder()

			router.ServeHTTP(answer, request)

			assert.Equal(t, tc.status, answer.Code)
			assert.Equal(t, tc.calls, svc.Calls)
		})
	}
}
