package wizard

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

type executedSteps struct {
	titles  []string
	workDir string
	err     error
}

func (e *executedSteps) execute(
	_ context.Context,
	req wizstep.Request,
	s domainstep.Step,
) error {
	e.titles = append(e.titles, s.Title())
	e.workDir = req.WorkDir
	return e.err
}

func probing(
	run DispatchFn,
) *wizard {
	return &wizard{dispatch: map[domainstep.StepType]DispatchFn{domainstep.StepTypeRun: run}}
}

func TestCheckProbeAnswerable_AnUnanswerableProbeIsVacuous(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		steps []domainstep.Step
	}{
		{name: "no steps"},
		{name: "empty command", steps: []domainstep.Step{
			domainstep.NewRunStep("detect", "", false, "5s", true),
		}},
		{name: "empty command after a good step", steps: []domainstep.Step{
			domainstep.NewRunStep("first", "true", false, "5s", true),
			domainstep.NewRunStep("second", "", false, "5s", true),
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.ErrorIs(t, checkProbeAnswerable(newTestReq(tc.steps...)), ErrVacuousProbe)
		})
	}
}

func TestCheckProbeAnswerable_AnswerableSteps_AreAccepted(
	t *testing.T,
) {
	require.NoError(t, checkProbeAnswerable(newTestReq(
		domainstep.NewDependenciesStep("deps"),
		domainstep.NewRunStep("detect", "true", false, "5s", true),
	)))
}

func TestProbe_FailingStep_DoesNotDetect(
	t *testing.T,
) {
	missing := errors.New("not found")
	executed := &executedSteps{err: missing}

	err := probing(executed.execute).probe(context.Background(), newTestReq(
		domainstep.NewRunStep("missing", "false", false, "5s", false),
		domainstep.NewRunStep("after", "true", false, "5s", false),
	))

	require.ErrorIs(t, err, missing)
	assert.Equal(t, []string{"missing"}, executed.titles, "no step may run after the answer is known")
}

func TestProbe_CancelledContext_DoesNotDetect(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	executed := &executedSteps{}

	err := probing(executed.execute).probe(ctx, newTestReq(domainstep.NewRunStep("echo", "echo hi", false, "5s", true)))

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, executed.titles)
}

func TestProbe_UnboundedStep_CutOffByCeiling(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		err := probing(func(
			ctx context.Context,
			_ wizstep.Request,
			_ domainstep.Step,
		) error {
			<-ctx.Done()
			return ctx.Err()
		}).probe(context.Background(), newTestReq(domainstep.NewRunStep("endless", "true", false, "5m", true)))

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, maxProbeDuration, time.Since(start))
	})
}

func TestProbe_NoWorkDir_RunsInAScratchDirectory(
	t *testing.T,
) {
	req := newTestReq(domainstep.NewRunStep("probe", "true", false, "5s", true))
	req.WorkDir = ""
	executed := &executedSteps{}

	require.NoError(t, probing(executed.execute).probe(context.Background(), req))

	assert.True(t, filepath.IsAbs(executed.workDir))
	assert.NoDirExists(t, executed.workDir, "the scratch directory is removed")
}

func TestProbe_NoTempDirectory_DoesNotDetect(
	t *testing.T,
) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("TMP", filepath.Join(t.TempDir(), "missing"))
	req := newTestReq(domainstep.NewRunStep("probe", "true", false, "5s", true))
	req.WorkDir = ""
	executed := &executedSteps{}

	require.ErrorIs(t, probing(executed.execute).probe(context.Background(), req), os.ErrNotExist)
	assert.Empty(t, executed.titles)
}
