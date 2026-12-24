package arrows_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
)

func answering(
	err error,
) func(context.Context, domain.Namespace) (diskusage.Usage, error) {
	return func(context.Context, domain.Namespace) (diskusage.Usage, error) {
		return diskusage.Usage{Bytes: 412345678, Files: 1204, MeasuredAt: time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC)}, err
	}
}

func TestMeasureUsage(
	t *testing.T,
) {
	testCases := []struct {
		name string
		path string
		err  error
		want int
		body string
	}{
		{
			name: "measured", path: encodedNS + "/usage", want: http.StatusOK,
			body: `{"success":true,"error":null,"data":{"bytes":412345678,"files":1204,"measured_at":"2026-12-23T14:05:00Z"}}`,
		},
		{
			name: "nothing is installed", path: encodedNS + "/usage", err: apperrors.ErrStateViolation, want: http.StatusUnprocessableEntity,
			body: `{"success":false,"error":"state violation","code":"state_violation","namespace":"github.com/user/repo"}`,
		},
		{
			name: "not a namespace", path: "/v0/arrow/nowhere/usage", want: http.StatusBadRequest,
			body: `{"success":false,"error":"invalid namespace","code":"invalid_namespace","namespace":"nowhere"}`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, r := setup(&mocks.ArrowService{MeasureUsageFn: answering(tc.err)})
			w := httptest.NewRecorder()

			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))

			assert.Equal(t, tc.want, w.Code)
			assert.JSONEq(t, tc.body, w.Body.String())
		})
	}
}

func TestMeasureUsage_AClientThatLeftGetsNoAnswer(
	t *testing.T,
) {
	ctx, leave := context.WithCancel(context.Background())
	_, r := setup(&mocks.ArrowService{MeasureUsageFn: func(asked context.Context, _ domain.Namespace) (diskusage.Usage, error) {
		leave()
		<-asked.Done()
		return diskusage.Usage{}, asked.Err()
	}})
	w := httptest.NewRecorder()

	r.ServeHTTP(w, httptest.NewRequestWithContext(ctx, http.MethodGet, encodedNS+"/usage", nil))

	assert.Empty(t, w.Body.String())
}
