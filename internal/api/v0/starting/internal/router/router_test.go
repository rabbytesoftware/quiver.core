package router_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/starting/internal/router"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases"
)

func TestNew_SaysThatCoreIsStarting(
	t *testing.T,
) {
	tests := map[string]string{
		"/v0/health": `{"status":"starting","reason":"wait"}`,
		"/v0/arrow":  `{"success":false,"error":"Core is starting: wait"}`,
	}
	handler := router.New(func() string { return "wait" })
	for path, want := range tests {
		t.Run(path, func(
			t *testing.T,
		) {
			answer := httptest.NewRecorder()

			handler.ServeHTTP(answer, httptest.NewRequest(http.MethodGet, path, nil))

			assert.Equal(t, http.StatusServiceUnavailable, answer.Code)
			assert.JSONEq(t, want, answer.Body.String())
		})
	}
}

func TestNewLocal_NamesWhoStartedCoreAndTakesAShutdown(
	t *testing.T,
) {
	stopped := false
	system := usecases.NewSystemUsecase(func() { stopped = true }, "0f8b")
	handler := router.NewLocal(func() string { return "wait" }, "0f8b", system)
	health, shutdown := httptest.NewRecorder(), httptest.NewRecorder()

	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/v0/health", nil))
	handler.ServeHTTP(shutdown, httptest.NewRequest(http.MethodPost, "/v0/system/shutdown", nil))

	assert.JSONEq(t, `{"status":"starting","reason":"wait","started_by":"0f8b"}`, health.Body.String())
	assert.Equal(t, http.StatusOK, shutdown.Code)
	assert.True(t, stopped)
}
