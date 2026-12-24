package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

type ownRuns struct {
	retarget.Retarget

	jobID string
}

func (o *ownRuns) TakeEnd(
	run domainRuntime.ArrowRuntime,
) bool {
	return run.LastReturn.JobID == o.jobID
}

type settledRuns struct {
	settle.Settler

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
	ends := &updateEnd{settler: settled, switching: &ownRuns{jobID: "switch"}}

	for _, jobID := range []string{"update", "switch"} {
		ends.OnUpdateEnded(t.Context(), domainRuntime.ArrowRuntime{LastReturn: &domainRuntime.Return{JobID: jobID}})
	}

	assert.Equal(t, []string{"update"}, settled.jobIDs)
}
