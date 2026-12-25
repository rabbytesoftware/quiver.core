package ending_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/ending"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type ownRuns struct {
	jobID string
}

func (o *ownRuns) TakeEnd(
	run domainRuntime.ArrowRuntime,
) bool {
	return run.LastReturn.JobID == o.jobID
}

type settledRuns struct {
	jobIDs []string
}

func (s *settledRuns) OnUpdateEnded(
	_ context.Context,
	run domainRuntime.ArrowRuntime,
) {
	s.jobIDs = append(s.jobIDs, run.LastReturn.JobID)
}

func TestUpdateEnd_TheRunOfASwitchDoesNotReachTheSettler(
	t *testing.T,
) {
	settled := &settledRuns{}
	ends := &ending.Ending{Settler: settled, Switching: &ownRuns{jobID: "switch"}}

	for _, jobID := range []string{"update", "switch"} {
		ends.OnUpdateEnded(t.Context(), domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{JobID: jobID}})
	}

	assert.Equal(t, []string{"update"}, settled.jobIDs)
}
