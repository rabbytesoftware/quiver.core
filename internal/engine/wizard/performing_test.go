package wizard

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestStart_StepOfAMethodBesideTheArrow_SignalsItsProgram(
	t *testing.T,
) {
	w := newTestWizard(t)
	program := startWaiter(t, os.Args[0])
	req := newTestReq(domainstep.NewSignalStep("kill", domainstep.SignalKindKill, "", true))
	req.Method, req.Beside = "restart_hard", true
	req.Process = domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program.process}}

	require.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, req).Outcome)

	program.quit()
	assert.False(t, isRunning(w, program.process))
}
