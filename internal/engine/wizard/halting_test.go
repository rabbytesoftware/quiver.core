package wizard

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func TestRun_Halted_NoFurtherStepBegins(
	t *testing.T,
) {
	exec := models.NewExecution(2)
	executed := 0
	r := newRunner(t, t.TempDir(), func(
		ctx context.Context,
		_ wizstep.Request,
		_ domainstep.DependenciesStep,
	) error {
		executed++
		go exec.Halt()
		<-ctx.Done()
		return ctx.Err()
	}, testExtractMaxBytes)
	req := newTestReq(domainstep.NewDependenciesStep("a"), domainstep.NewDependenciesStep("b"))

	outcome := r.runSteps(t.Context(), req, nil, exec)
	exec.Finish(outcome)

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, outcome)
	assert.Equal(t, 1, executed)
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, r.runSteps(t.Context(), req, nil, exec))
	assert.Equal(t, 1, executed)
}
