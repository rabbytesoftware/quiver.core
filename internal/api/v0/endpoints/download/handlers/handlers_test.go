package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/endpoints/download"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestMain(
	m *testing.M,
) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

func ask(
	svc *mocks.DownloadService,
	method string,
	path string,
	body string,
) *httptest.ResponseRecorder {
	router := gin.New()
	download.Register(router.Group(""), svc, nil)
	answer := httptest.NewRecorder()
	router.ServeHTTP(answer, httptest.NewRequest(method, path, strings.NewReader(body)))
	return answer
}

func TestQueue_AnswersWhatIsStored(
	t *testing.T,
) {
	svc := &mocks.DownloadService{Current: downloadjob.Queue{Paused: true}}

	answer := ask(svc, http.MethodGet, "/download", "")

	assert.Equal(t, http.StatusOK, answer.Code)
	assert.JSONEq(t, `{"success":true,"error":null,"data":{"paused":true,"jobs":[]}}`, answer.Body.String())
}

func TestMove_NeedsAPosition(
	t *testing.T,
) {
	for _, body := range []string{"", "{}", `{"position":-1}`, `{"position":"first"}`} {
		t.Run(body, func(t *testing.T) {
			svc := &mocks.DownloadService{}

			answer := ask(svc, http.MethodPost, "/download/a/move", body)

			assert.Equal(t, http.StatusBadRequest, answer.Code)
			assert.Empty(t, svc.Calls)
		})
	}
}

func TestHandlers_AnOrderReachesTheQueue(
	t *testing.T,
) {
	testCases := []struct {
		method string
		path   string
		body   string
		call   string
	}{
		{http.MethodPost, "/download/a/pause", "", "pause a"},
		{http.MethodPost, "/download/a/resume", "", "resume a"},
		{http.MethodPost, "/download/a/move", `{"position":0}`, "move a 0"},
		{http.MethodDelete, "/download/a", "", "cancel a"},
		{http.MethodDelete, "/download", "", "clear finished"},
	}
	for _, tc := range testCases {
		t.Run(tc.call, func(t *testing.T) {
			svc := &mocks.DownloadService{}

			answer := ask(svc, tc.method, tc.path, tc.body)

			assert.Equal(t, http.StatusOK, answer.Code)
			assert.JSONEq(t, `{"success":true,"error":null}`, answer.Body.String())
			assert.Equal(t, []string{tc.call}, svc.Calls)
		})
	}
}

func TestHandlers_ARefusalNamesItsReason(
	t *testing.T,
) {
	testCases := []struct {
		method string
		path   string
		err    error
		status int
		code   string
	}{
		{http.MethodPost, "/download/a/pause", apperrors.ErrDownloadNotFront, http.StatusUnprocessableEntity, "download_not_front"},
		{http.MethodPost, "/download/a/resume", apperrors.ErrDownloadFinished, http.StatusUnprocessableEntity, "download_finished"},
		{http.MethodPost, "/download/a/move", apperrors.ErrDownloadNotFound, http.StatusNotFound, "download_not_found"},
		{http.MethodDelete, "/download/a", apperrors.ErrDownloadAlreadyInstalling, http.StatusUnprocessableEntity, "download_already_installing"},
		{http.MethodDelete, "/download", assert.AnError, http.StatusInternalServerError, "internal"},
		{http.MethodGet, "/download", assert.AnError, http.StatusInternalServerError, "internal"},
	}
	for _, tc := range testCases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			answer := ask(&mocks.DownloadService{Err: tc.err}, tc.method, tc.path, `{"position":1}`)

			assert.Equal(t, tc.status, answer.Code)
			assert.Contains(t, answer.Body.String(), `"code":"`+tc.code+`"`)
		})
	}
}
