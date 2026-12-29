package health_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	health "github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/health/handlers"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

func TestCheck_SaysOKAndWhoStartedCore(
	t *testing.T,
) {
	tests := map[string]string{
		"":     `{"status":"ok"}`,
		"0f8b": `{"status":"ok","started_by":"0f8b"}`,
	}
	for startedBy, want := range tests {
		t.Run(want, func(
			t *testing.T,
		) {
			r := gin.New()
			r.GET("/v0/health", health.New(startedBy).Check)

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v0/health", nil))

			assert.Equal(t, http.StatusOK, w.Code)
			assert.JSONEq(t, want, w.Body.String())
		})
	}
}
