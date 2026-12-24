package starting

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewRouter_SaysThatCoreIsStarting(
	t *testing.T,
) {
	tests := map[string]string{
		"/v0/health": `{"status":"starting","reason":"wait"}`,
		"/v0/arrow":  `{"success":false,"error":"Core is starting: wait"}`,
	}
	router := newRouter(func() string { return "wait" }, "")
	for path, want := range tests {
		t.Run(path, func(
			t *testing.T,
		) {
			answer := httptest.NewRecorder()

			router.ServeHTTP(answer, httptest.NewRequest(http.MethodGet, path, nil))

			assert.Equal(t, http.StatusServiceUnavailable, answer.Code)
			assert.JSONEq(t, want, answer.Body.String())
		})
	}
}
