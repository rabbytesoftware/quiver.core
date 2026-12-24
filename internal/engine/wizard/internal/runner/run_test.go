package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func TestRun_StepFailure_ExitOnFailure(
	t *testing.T,
) {
	r := newRunner(t, t.TempDir(), nil, testExtractMaxBytes)
	s := domainstep.NewRunStep("fail", "false", false, "5s", true)

	rec := runSync(context.Background(), r, newTestReq(s))

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Started)
	assert.Equal(t, []int{0}, rec.Failed)
}

func TestRun_StepFailure_ContinueOnFailure(
	t *testing.T,
) {
	r := newRunner(t, t.TempDir(), nil, testExtractMaxBytes)
	fail := domainstep.NewRunStep("fail", "false", false, "5s", false)
	ok := domainstep.NewRunStep("ok", "echo done", false, "5s", true)

	rec := runSync(context.Background(), r, newTestReq(fail, ok))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0, 1}, rec.Started)
	assert.Equal(t, []int{0}, rec.Failed)
	assert.Equal(t, []int{1}, rec.Completed)
}

func TestRun_StepsFail_EachSaysWhatItPrinted(
	t *testing.T,
) {
	file, err := os.OpenFile(filepath.Join(t.TempDir(), "printed.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	req := newTestReq(
		domainstep.NewRunStep("first", "echo one&&exit 1", false, "5s", false),
		domainstep.NewRunStep("second", "echo three&&exit 1", false, "5s", true),
	)
	req.Output = models.Output{File: file, Position: func() int64 {
		info, err := file.Stat()
		require.NoError(t, err)
		return info.Size()
	}}

	rec := runSync(t.Context(), newRunner(t, t.TempDir(), nil, testExtractMaxBytes), req)

	first, both := int64(len("one"+endOfLine())), int64(len("one"+endOfLine()+"three"+endOfLine()))
	assert.Equal(t, []models.Passage{{To: first}, {From: first, To: both}}, rec.Printed)
}

func TestRun_ContextCancelled_StepsAbort(
	t *testing.T,
) {
	r := newRunner(t, t.TempDir(), nil, testExtractMaxBytes)
	long := domainstep.NewRunStep("sleep", "sleep 10", false, "30s", true)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	rec := runSync(ctx, r, newTestReq(long))
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rec.Outcome)
}

func TestRun_CtxCancelledBetweenSteps_StopsEarly(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	executed := 0
	r := newRunner(t, t.TempDir(), func(
		c context.Context,
		_ wizstep.Request,
		_ domainstep.DependenciesStep,
	) error {
		executed++
		cancel()
		return nil
	}, testExtractMaxBytes)

	s1 := domainstep.NewDependenciesStep("a")
	s2 := domainstep.NewDependenciesStep("b")

	rec := runSync(ctx, r, newTestReq(s1, s2))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rec.Outcome)
	assert.Equal(t, 1, executed, "only first step should have executed")
}

func TestRun_CtxCancelledDuringLastStep_ReturnsCancelled(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(context.Background())

	r := newRunner(t, t.TempDir(), func(
		_ context.Context,
		_ wizstep.Request,
		_ domainstep.DependenciesStep,
	) error {
		cancel()
		return nil
	}, testExtractMaxBytes)

	rec := runSync(ctx, r, newTestReq(domainstep.NewDependenciesStep("last")))
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rec.Outcome)
}

func TestRun_RunUIClosesBeforeTheNextStepRuns(
	t *testing.T,
) {
	req := newTestReq(
		domainstep.NewRunStep("chat", "echo hi", false, "5s", true).WithUI(domainstep.UIOptions{}),
		domainstep.NewRunStep("after", "echo after", false, "5s", true),
	)
	req.Variables = map[string]string{domain.VarArrowUIListen: "/run/x.sock"}

	rec := runSync(context.Background(), newRunner(t, t.TempDir(), nil, testExtractMaxBytes), req)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0, 1}, rec.Completed)
	assert.Equal(t, 1, rec.SurfacesClosed)
}

func TestRun_ExposeSteps_ReportEachEntryWithoutFailingTheRun(
	t *testing.T,
) {
	s := newExposeSandbox(t)
	ns := domain.Namespace("github.com/acme/tool@v1")
	wd := s.workdir(t, ns)
	require.NoError(t, os.WriteFile(filepath.Join(s.bin, "clash"), []byte("mine"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(wd, "clash"), []byte("x"), 0o700))

	rec := s.run(ns, domain.MethodInstall, wd,
		domainstep.NewRunStep("prepare", "true", false, "", true),
		domainstep.NewExposeStep("cli", "tool", "${INSTALL_PATH}/tool"),
		domainstep.NewExposeStep("cli", "clash", "${INSTALL_PATH}/clash"),
	)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0, 1, 2}, rec.Started)
	assert.Equal(t, []int{0, 1}, rec.Completed)
	assert.Equal(t, []int{2}, rec.Failed)
	assert.Equal(t, filepath.Join(wd, "tool"), s.link(t, "tool"))
}

func TestRun_ExposeAutoStepThatFindsNothing_CompletesWithANote(
	t *testing.T,
) {
	s := newExposeSandbox(t)
	ns := domain.Namespace("github.com/acme/tool@v1")
	wd := s.emptyWorkdir(t, ns)

	rec := s.run(ns, domain.MethodInstall, wd,
		domainstep.NewExposeStep("desktop", "Tool", domain.ExposeAuto),
		domainstep.NewExposeStep("cli", "tool", domain.ExposeAuto),
	)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0, 1}, rec.Completed)
	assert.Empty(t, rec.Failed)
	assert.Contains(t, rec.Notes, 0)
	assert.Contains(t, rec.Notes, 1)
}

func TestRun_ExposeStepsAfterAFatalFailure_NeverRun(
	t *testing.T,
) {
	s := newExposeSandbox(t)
	ns := domain.Namespace("github.com/acme/tool@v1")
	wd := s.workdir(t, ns)

	rec := s.run(ns, domain.MethodInstall, wd,
		domainstep.NewRunStep("broken", "false", false, "", true),
		domainstep.NewExposeStep("cli", "tool", "${INSTALL_PATH}/tool"),
	)

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Started)
	assert.NoFileExists(t, filepath.Join(s.bin, "tool"))
}

func TestRun_ExposeStepsOnBothSidesOfARun_AreAllReported(
	t *testing.T,
) {
	s := newExposeSandbox(t)
	ns := domain.Namespace("github.com/acme/tool@v1")
	wd := s.workdir(t, ns)
	expose := domainstep.NewExposeStep("cli", "tool", "${INSTALL_PATH}/tool")
	marker := filepath.Join(t.TempDir(), "ran")
	run := domainstep.NewRunStep("r", "touch "+marker, false, "", true)

	rec := s.run(ns, domain.MethodInstall, wd, expose, expose, run, expose)

	assert.Equal(t, []int{0, 1, 2, 3}, rec.Started)
	assert.FileExists(t, marker, "the run step between the entries runs")
}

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

	outcome := r.Run(t.Context(), req, nil, exec)
	exec.Finish(outcome)

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, outcome)
	assert.Equal(t, 1, executed)
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, r.Run(t.Context(), req, nil, exec))
	assert.Equal(t, 1, executed)
}
