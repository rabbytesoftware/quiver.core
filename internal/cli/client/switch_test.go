package client_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func saying(
	message string,
) require.ErrorAssertionFunc {
	return func(
		t require.TestingT,
		err error,
		_ ...any,
	) {
		require.ErrorContains(t, err, message)
	}
}

func TestSwitchArrow(
	t *testing.T,
) {
	testCases := []struct {
		name        string
		status      int
		payload     string
		wantJob     string
		wantStarted bool
		check       require.ErrorAssertionFunc
	}{
		{name: "a job", status: http.StatusAccepted, payload: `{"success":true,"data":{"job_id":"job-1"}}`, wantJob: "job-1", wantStarted: true, check: require.NoError},
		{name: "renamed at once", status: http.StatusOK, payload: `{"success":true}`, check: require.NoError},
		{name: "refused", status: http.StatusConflict, payload: `{"success":false,"error":"it is already in the library"}`, check: saying("it is already in the library")},
		{name: "an answer that is no job", status: http.StatusAccepted, payload: `{"success":true,"data":7}`, wantStarted: true, check: saying("client: decode accepted job")},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			srv, rec := fakeDaemon(t, tc.status, tc.payload)

			job, started, err := newClient(t, srv).SwitchArrow(t.Context(), "github.com/user/app@stable", "nightly", map[string]string{"PORT": "80"})

			assert.Equal(t, tc.wantJob, job)
			assert.Equal(t, tc.wantStarted, started)
			assert.Equal(t, record{
				method: http.MethodPost,
				path:   "/v0/arrow/github.com%2Fuser%2Fapp@stable/switch",
				body:   `{"selector":"nightly","variables":{"PORT":"80"}}`,
			}, *rec)
			tc.check(t, err)
		})
	}
}
