package arrows_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const switchPath = encodedNS + "@stable/switch"

type askedSwitch struct {
	ns       domain.Namespace
	selector string
	vars     map[string]string
}

func postSwitch(
	path string,
	body string,
	svc *mocks.ArrowService,
) *httptest.ResponseRecorder {
	_, r := setup(svc)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	r.ServeHTTP(w, req)
	return w
}

func switchAnswering(
	job downloadjob.Job,
	queued bool,
	err error,
) (svc *mocks.ArrowService, asked *[]askedSwitch) {
	asked = &[]askedSwitch{}
	svc = &mocks.ArrowService{ArrowSwitch: mocks.ArrowSwitch{SwitchFn: func(
		_ context.Context,
		ns domain.Namespace,
		selector string,
		vars map[string]string,
	) (downloadjob.Job, bool, error) {
		*asked = append(*asked, askedSwitch{ns: ns, selector: selector, vars: vars})
		return job, queued, err
	}}}
	return svc, asked
}

func TestSwitch_Answers(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		body       string
		job        downloadjob.Job
		queued     bool
		wantStatus int
		wantBody   string
		wantAsked  askedSwitch
	}{
		{
			name: "a job", body: `{"selector":" nightly ","variables":{"PORT":"80"}}`,
			job: downloadjob.Job{ID: "job-1"}, queued: true,
			wantStatus: http.StatusAccepted,
			wantBody:   `{"success":true,"error":null,"namespace":"github.com/user/repo@stable","data":{"job_id":"job-1"}}`,
			wantAsked:  askedSwitch{ns: "github.com/user/repo@stable", selector: "nightly", vars: map[string]string{"PORT": "80"}},
		},
		{
			name: "renamed at once", body: `{"selector":"C9"}`,
			job:        downloadjob.Job{Namespace: "github.com/user/repo@stable", SwitchTo: "github.com/user/repo@c9f1e2d"},
			wantStatus: http.StatusOK,
			wantBody:   `{"success":true,"error":null,"namespace":"github.com/user/repo@c9f1e2d"}`,
			wantAsked:  askedSwitch{ns: "github.com/user/repo@stable", selector: "C9"},
		},
		{
			name: "quiver's own row follows it, and nothing is ahead", body: `{"selector":"beta"}`,
			job:        downloadjob.Job{Namespace: "github.com/user/repo@beta"},
			wantStatus: http.StatusOK,
			wantBody:   `{"success":true,"error":null,"namespace":"github.com/user/repo@beta"}`,
			wantAsked:  askedSwitch{ns: "github.com/user/repo@stable", selector: "beta"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc, asked := switchAnswering(tc.job, tc.queued, nil)

			w := postSwitch(switchPath, tc.body, svc)

			assert.Equal(t, tc.wantStatus, w.Code)
			assert.JSONEq(t, tc.wantBody, w.Body.String())
			assert.Equal(t, []askedSwitch{tc.wantAsked}, *asked)
		})
	}
}

func TestSwitch_ARequestThatSaysNothing_IsRefused(
	t *testing.T,
) {
	testCases := []struct {
		name string
		path string
		body string
	}{
		{name: "a namespace that is none", path: "/v0/arrow/repo/switch", body: `{"selector":"nightly"}`},
		{name: "no json", path: switchPath, body: `nightly`},
		{name: "no selector", path: switchPath, body: `{"variables":{}}`},
		{name: "an empty selector", path: switchPath, body: `{"selector":"  "}`},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc, asked := switchAnswering(downloadjob.Job{}, false, nil)

			w := postSwitch(tc.path, tc.body, svc)

			assert.Equal(t, http.StatusBadRequest, w.Code)
			assertFailure(t, w.Body.Bytes())
			assert.Empty(t, *asked)
		})
	}
}

func TestSwitch_ARefusal_CarriesItsStatus(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "it runs", err: apperrors.ErrArrowRunning, wantStatus: http.StatusUnprocessableEntity},
		{name: "a method runs beside it", err: apperrors.ErrMethodRunning, wantStatus: http.StatusUnprocessableEntity},
		{name: "it is busy", err: apperrors.ErrStateViolation, wantStatus: http.StatusUnprocessableEntity},
		{name: "another arrow names this version", err: apperrors.ErrVersionNeeded, wantStatus: http.StatusUnprocessableEntity},
		{name: "the new name is taken", err: apperrors.ErrAlreadyExists, wantStatus: http.StatusConflict},
		{name: "no such version", err: apperrors.ErrNotFound, wantStatus: http.StatusNotFound},
		{name: "a selector that names nothing", err: apperrors.ErrInvalidNamespace, wantStatus: http.StatusBadRequest},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := switchAnswering(downloadjob.Job{}, false, tc.err)

			w := postSwitch(switchPath, `{"selector":"nightly"}`, svc)

			assert.Equal(t, tc.wantStatus, w.Code)
			assertFailure(t, w.Body.Bytes())
		})
	}
}
