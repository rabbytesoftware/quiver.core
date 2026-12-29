package handlers_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/runtime/handlers"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestDownload_ChangeAndCancel(
	t *testing.T,
) {
	missing := fmt.Errorf("download: %w", apperrors.ErrNotFound)
	testCases := []struct {
		name    string
		method  string
		body    string
		err     error
		status  int
		changes []domainRuntime.DownloadChange
	}{
		{name: "pause", method: http.MethodPatch, body: `{"paused":true}`, status: http.StatusNoContent, changes: []domainRuntime.DownloadChange{{Paused: new(true)}}},
		{name: "resume in front", method: http.MethodPatch, body: `{"paused":false,"place":0}`, status: http.StatusNoContent, changes: []domainRuntime.DownloadChange{{Paused: new(false), Place: new(0)}}},
		{name: "nothing to change", method: http.MethodPatch, body: `{}`, status: http.StatusBadRequest},
		{name: "a place before the first", method: http.MethodPatch, body: `{"place":-1}`, status: http.StatusBadRequest},
		{name: "no json", method: http.MethodPatch, body: `pause`, status: http.StatusBadRequest},
		{name: "change without a download", method: http.MethodPatch, body: `{"place":1}`, err: missing, status: http.StatusNotFound, changes: []domainRuntime.DownloadChange{{Place: new(1)}}},
		{name: "cancel", method: http.MethodDelete, status: http.StatusNoContent},
		{name: "cancel without a download", method: http.MethodDelete, err: missing, status: http.StatusNotFound},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			svc := &mocks.RuntimeService{DownloadErr: tc.err}
			h, r := handlers.New(svc), gin.New()
			r.UseRawPath, r.UnescapePathValues = true, true
			r.PATCH("/v0/runtime/:ns/download", h.ChangeDownload)
			r.DELETE("/v0/runtime/:ns/download", h.CancelDownload)
			w := httptest.NewRecorder()

			r.ServeHTTP(w, httptest.NewRequest(tc.method, encodedNS+"/download", strings.NewReader(tc.body)))

			assert.Equal(t, tc.status, w.Code)
			assert.Equal(t, tc.changes, svc.DownloadChanges)
		})
	}
}
