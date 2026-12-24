package lifecycle_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type unendingQueue struct {
	downloadqueue.DownloadQueue

	isUnending atomic.Bool
	refused    chan struct{}
}

func (q *unendingQueue) EndWait(
	ctx context.Context,
	id string,
) error {
	if !q.isUnending.Load() {
		return q.DownloadQueue.EndWait(ctx, id)
	}
	select {
	case q.refused <- struct{}{}:
	default:
	}
	return assert.AnError
}

func (s *switching) leaveHalfARename() (removed *[]domain.Namespace) {
	removed = &[]domain.Namespace{}
	s.arrow.ListRowsFn = func(
		context.Context,
	) ([]domain.Namespace, error) {
		return []domain.Namespace{row, switchedRow}, nil
	}
	s.arrow.GetFn = func(
		_ context.Context,
		ns domain.Namespace,
	) (*domain.Arrow, error) {
		return &domain.Arrow{Namespace: ns, SwitchedFrom: map[domain.Namespace]domain.Namespace{switchedRow: row}[ns]}, nil
	}
	s.arrow.RemoveFn = func(
		_ context.Context,
		ns domain.Namespace,
	) error {
		*removed = append(*removed, ns)
		return nil
	}
	return removed
}

func TestGoOnWithJobs_ARenameThatWasCutOff_IsFinished(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateAbsent)
	removed := s.leaveHalfARename()

	s.lc.GoOnWithJobs(t.Context())

	assert.Equal(t, []domain.Namespace{row}, *removed)
}

func TestGoOnWithJobs_AQueueThatCannotBeRead_LeavesTheRenameToTheNextStart(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateAbsent)
	removed := s.leaveHalfARename()
	ctx, stop := context.WithCancel(t.Context())
	stop()

	s.lc.GoOnWithJobs(ctx)

	assert.Empty(t, *removed)
}

func TestSwitch_ThatItsAppIsClosedCannotBeWritten_NothingChangesTheArrow(
	t *testing.T,
) {
	s := switchingFrom(t, domain.ArrowStateReady)
	isClosed := atomic.Bool{}
	s.runtime.IsAtRestFn = func(context.Context, domain.Namespace) (bool, error) { return isClosed.Load(), nil }
	s.runtime.AwaitRestFn = func(context.Context, domain.Namespace) error {
		isClosed.Store(true)
		return nil
	}
	began := []string{}
	s.runtime.BeginExecutionFn = func(_ context.Context, _ domain.Namespace, method string, _ map[string]string) error {
		began = append(began, method)
		return nil
	}
	s.queue.isUnending.Store(true)
	s.start(t)
	job, _, err := s.lc.Switch(t.Context(), row, "nightly", nil)
	require.NoError(t, err)
	<-s.began
	s.end(job.ID, domainRuntime.ExecutionOutcomeSuccess)
	<-s.queue.refused

	for _, method := range []string{domain.MethodInstall, domain.MethodUpdate, domain.MethodUninstall} {
		require.ErrorIs(t, s.lc.Execute(t.Context(), row, method, nil), apperrors.ErrStateViolation, method)
	}
	assert.Empty(t, began)
}
