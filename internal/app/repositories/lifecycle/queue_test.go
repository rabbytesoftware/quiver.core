package lifecycle_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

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
