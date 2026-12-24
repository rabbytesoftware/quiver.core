package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type lateRunner struct {
	jobrunner.JobRunner
	err error
}

func (r lateRunner) Concluded(
	context.Context,
	string,
) error {
	return r.err
}

func TestConcluded_AnEndThatIsNotRecordedInTime(
	t *testing.T,
) {
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	testCases := []struct {
		name string
		ctx  context.Context
		err  error
		want error
	}{
		{"recorded", t.Context(), nil, nil},
		{"not within the grace", t.Context(), context.DeadlineExceeded, apperrors.ErrStateViolation},
		{"the caller left", gone, context.Canceled, context.Canceled},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := &lifecycle{jobs: lateRunner{err: tc.err}}

			require.ErrorIs(t, l.concluded(tc.ctx, downloadjob.Job{ID: "a", Namespace: "github.com/user/app@stable"}), tc.want)
		})
	}
}
