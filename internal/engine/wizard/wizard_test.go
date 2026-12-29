package wizard

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/mocks"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

// testRecord holds events collected from an Execution for assertions.
type testRecord struct {
	Started   []int
	Completed []int
	Failed    []int
	PIDs      []int
	Surfaces  []*domainRuntime.Surface
	// SurfacesClosed counts EventKindSurfaceClosed events.
	SurfacesClosed int
	Notes          map[int]string
	Outcome        domainRuntime.ExecutionOutcome
}

func collectEvents(
	exec Execution,
) testRecord {
	var rec testRecord
	for e := range exec.Events() {
		switch e.Kind {
		case EventKindStepStarted:
			rec.Started = append(rec.Started, e.StepIndex)
		case EventKindStepCompleted:
			rec.Completed = append(rec.Completed, e.StepIndex)
			if e.Note != "" {
				if rec.Notes == nil {
					rec.Notes = map[int]string{}
				}
				rec.Notes[e.StepIndex] = e.Note
			}
		case EventKindStepFailed:
			rec.Failed = append(rec.Failed, e.StepIndex)
		case EventKindPID:
			rec.PIDs = append(rec.PIDs, e.PID)
		case EventKindSurface:
			rec.Surfaces = append(rec.Surfaces, e.Surface)
		case EventKindSurfaceClosed:
			rec.SurfacesClosed++
		case EventKindEnded, EventKindStillRunning, EventKindDetached, EventKindStepProgress:
		}
	}
	rec.Outcome = exec.Outcome()
	return rec
}

func runSync(
	ctx context.Context,
	w Wizard,
	req RunRequest,
) testRecord {
	return collectEvents(w.Start(ctx, req))
}

const testExtractMaxBytes = int64(1 << 20)

func newTestWizard(t *testing.T) Wizard {
	t.Helper()
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)
	return w
}

func newTestReq(steps ...domainstep.Step) RunRequest {
	return RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    "_install",
		Variables: map[string]string{},
		Steps:     steps,
		WorkDir:   os.TempDir(),
	}
}

func TestNew(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)
	require.NotNil(t, w)
	assert.Implements(t, (*Wizard)(nil), w)
}

func TestStart_EmptySteps(t *testing.T) {
	w := newTestWizard(t)
	rec := runSync(context.Background(), w, newTestReq())

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Empty(t, rec.Started)
	assert.Empty(t, rec.Completed)
	assert.Empty(t, rec.Failed)
}

func TestStart_StepTypeMismatch_NoPanic(t *testing.T) {
	w := newTestWizard(t)
	s := mocks.Step{TypeVal: domainstep.StepTypeRun, ExitOnFailureVal: true}

	assert.NotPanics(t, func() {
		rec := runSync(context.Background(), w, newTestReq(s))
		assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rec.Outcome)
	})
}

func gzipBytes(
	t *testing.T,
	body string,
) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, err := gz.Write([]byte(body))
	require.NoError(t, err)
	require.NoError(t, gz.Close())

	return buf.Bytes()
}

func TestStart_ExtractAndPortableSteps_Dispatched(t *testing.T) {
	kinds := []struct {
		name string
		step domainstep.Step
		file string
		data []byte
		want string
	}{
		{
			name: "extract",
			step: domainstep.NewExtractStep("unpack", "tool.gz", "bin", "", true),
			file: "tool.gz",
			data: gzipBytes(t, "extracted tool"),
			want: "extracted tool",
		},
		{
			name: "portable",
			step: domainstep.NewPortableStep("materialize", "tool", "bin", "", true),
			file: "tool",
			data: []byte("\x7fELFportable tool"),
			want: "\x7fELFportable tool",
		},
	}
	ceilings := []struct {
		name        string
		maxBytes    int64
		wantOutcome domainRuntime.ExecutionOutcome
	}{
		{name: "within ceiling", maxBytes: testExtractMaxBytes, wantOutcome: domainRuntime.ExecutionOutcomeSuccess},
		{name: "over ceiling", maxBytes: 4, wantOutcome: domainRuntime.ExecutionOutcomeFailed},
	}

	for _, kind := range kinds {
		for _, ceiling := range ceilings {
			t.Run(kind.name+" "+ceiling.name, func(t *testing.T) {
				w, err := New(nil, ceiling.maxBytes, WithSandboxHome(t.TempDir()))
				require.NoError(t, err)
				dir := t.TempDir()
				require.NoError(t, os.WriteFile(filepath.Join(dir, kind.file), kind.data, 0o600))
				req := newTestReq(kind.step)
				req.WorkDir = dir

				rec := runSync(context.Background(), w, req)

				assert.Equal(t, ceiling.wantOutcome, rec.Outcome)
				if ceiling.wantOutcome != domainRuntime.ExecutionOutcomeSuccess {
					return
				}
				data, err := os.ReadFile(filepath.Join(dir, "bin", "tool"))
				require.NoError(t, err)
				assert.Equal(t, kind.want, string(data))
			})
		}
	}
}

func TestStart_UnknownStepType_Continue(t *testing.T) {
	w := newTestWizard(t)
	rec := runSync(context.Background(), w, newTestReq(mocks.Step{TypeVal: "unknown"}))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Failed)
}

func TestStart_UnknownStepType_ExitOnFailure(t *testing.T) {
	w := newTestWizard(t)
	s := mocks.Step{TypeVal: "unknown", ExitOnFailureVal: true}

	rec := runSync(context.Background(), w, newTestReq(s))

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Failed)
}

func TestStart_SingleRunStep(t *testing.T) {
	w := newTestWizard(t)
	s := domainstep.NewRunStep("echo", "echo hello", false, "5s", true)

	rec := runSync(context.Background(), w, newTestReq(s))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Started)
	assert.Equal(t, []int{0}, rec.Completed)
	assert.Empty(t, rec.Failed)
}

func TestStart_StepFailure_ExitOnFailure(t *testing.T) {
	w := newTestWizard(t)
	s := domainstep.NewRunStep("fail", "false", false, "5s", true)

	rec := runSync(context.Background(), w, newTestReq(s))

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Started)
	assert.Equal(t, []int{0}, rec.Failed)
}

func TestStart_StepFailure_ContinueOnFailure(t *testing.T) {
	w := newTestWizard(t)
	fail := domainstep.NewRunStep("fail", "false", false, "5s", false)
	ok := domainstep.NewRunStep("ok", "echo done", false, "5s", true)

	rec := runSync(context.Background(), w, newTestReq(fail, ok))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0, 1}, rec.Started)
	assert.Equal(t, []int{0}, rec.Failed)
	assert.Equal(t, []int{1}, rec.Completed)
}

func TestStart_ContextCancelled_StepsAbort(t *testing.T) {
	w := newTestWizard(t)
	long := domainstep.NewRunStep("sleep", "sleep 10", false, "30s", true)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	rec := runSync(ctx, w, newTestReq(long))
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rec.Outcome)
}

func TestStart_CtxCancelledBetweenSteps_StopsEarly(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	executed := 0
	w, err := New(func(c context.Context, _ wizstep.Request, _ domainstep.DependenciesStep) error {
		executed++
		cancel()
		return nil
	}, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	s1 := domainstep.NewDependenciesStep("a")
	s2 := domainstep.NewDependenciesStep("b")

	rec := runSync(ctx, w, newTestReq(s1, s2))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rec.Outcome)
	assert.Equal(t, 1, executed, "only first step should have executed")
}

func TestStart_RunStep_EmitsPIDEvent(t *testing.T) {
	w := newTestWizard(t)
	s := domainstep.NewRunStep("echo", "echo hello", false, "5s", true)

	rec := runSync(context.Background(), w, newTestReq(s))

	require.Len(t, rec.PIDs, 1, "should emit exactly one PID event")
	assert.Greater(t, rec.PIDs[0], 0)
}

func TestWizard_Shutdown_Empty(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	err = w.Shutdown(context.Background())
	require.NoError(t, err)
}

func TestWizard_Shutdown_CancelledContext(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = w.Shutdown(ctx)
}

func TestWizard_Shutdown_CancelsActiveExecution(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	long := domainstep.NewRunStep("sleep", "sleep 10", false, "30s", true)
	exec := w.Start(context.Background(), newTestReq(long))

	// Consume events until the PID fires (process has started), then shut down.
	// Remaining events drain naturally as the execution is cancelled.
	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			go w.Shutdown(context.Background())
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, exec.Outcome())
}

func TestWizard_Shutdown_DoesNotCancelExecuteMethodExecution(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	long := domainstep.NewRunStep("sleep", "sleep 2", false, "30s", true)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodExecute,
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)

	// Wait for the process to actually start, then shut the wizard down.
	// _execute survives shutdown, so Shutdown returns immediately without
	// waiting for this execution — the loop keeps draining below (rather
	// than breaking here) so the assertion below only runs once Finish has
	// actually closed the events channel, regardless of how fast Shutdown
	// itself returns.
	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
		}
	}

	// The sleep must complete naturally (outcome Success), not be cancelled
	// by the Shutdown call above — proving it genuinely outlived the wizard's
	// own shutdown signal rather than merely racing it.
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, exec.Outcome())
}

func TestWizard_Shutdown_CancelsAnExecutionThatHoldsASurface(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	long := domainstep.NewRunStep("sleep", "sleep 30", false, "60s", true).
		WithUI(domainstep.UIOptions{Static: "."})
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodExecute,
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)

	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, exec.Outcome())
}

func TestWizard_Shutdown_DoesNotCancelCustomMethodExecution(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	long := domainstep.NewRunStep("sleep", "sleep 2", false, "30s", true)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    "start", // a manifest-defined custom method (see methods.start), not one of the four one-shot lifecycle methods
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)

	// Mirrors TestWizard_Shutdown_DoesNotCancelExecuteMethodExecution: the
	// cancel-on-shutdown set is a finite whitelist of the four one-shot
	// lifecycle methods, not everything-but-_execute — a custom method (as
	// used by the service-running integration fixture's methods.start) must
	// survive shutdown exactly like _execute does.
	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, exec.Outcome())
}

func TestWizard_Shutdown_DoesNotWaitForSurvivingExecution(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	long := domainstep.NewRunStep("sleep", "sleep 2", false, "30s", true)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodExecute,
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long},
		WorkDir:   os.TempDir(),
	}
	ctx, end := context.WithCancel(context.Background())
	exec := w.Start(ctx, req)
	t.Cleanup(func() {
		end()
		<-exec.Done()
	})

	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			break
		}
	}

	// A surviving _execute must not be waited on: bound Shutdown far below
	// the still-running sleep 2 and require it to return nil, not
	// DeadlineExceeded. Before splitting w.wg to exclude survivors, Shutdown
	// blocked on every active execution regardless of method, so this would
	// have timed out here.
	soon, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	require.NoError(t, w.Shutdown(soon))
}

func TestStart_CtxCancelledDuringLastStep_ReturnsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	w, err := New(func(_ context.Context, _ wizstep.Request, _ domainstep.DependenciesStep) error {
		cancel() // step succeeds but context is cancelled mid-execution
		return nil
	}, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	rec := runSync(ctx, w, newTestReq(domainstep.NewDependenciesStep("last")))
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, rec.Outcome)
}

func TestNew_WithDepExecutor_InvokedOnDependenciesStep(t *testing.T) {
	called := false
	w, err := New(func(_ context.Context, _ wizstep.Request, _ domainstep.DependenciesStep) error {
		called = true
		return nil
	}, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	dep := domainstep.NewDependenciesStep("test")
	rec := runSync(context.Background(), w, RunRequest{
		Namespace: "github.com/test/arrow",
		Method:    "_install",
		Steps:     []domainstep.Step{dep},
	})

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.True(t, called)
}

func TestWizard_New_CreatesNonNilWizard(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)
	require.NotNil(t, w)
}

// ─── Probe ───────────────────────────────────────────────────────────────────

// TestProbe_NoSteps_DoesNotDetect: a probe with nothing to run has verified
// nothing, and a probe's success is a decision to skip installing software.
// "Every step succeeded" is vacuously true of no steps, so answering yes here
// would mark an arrow already-installed on the strength of an empty list.
// markIfPreinstalled never asks — it returns before probing when a manifest
// declares no preinstalled steps for this platform — so this is the floor
// under that, not a path anything reaches today.
func TestProbe_NoSteps_DoesNotDetect(t *testing.T) {
	w := newTestWizard(t)

	err := w.Probe(context.Background(), newTestReq())

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrVacuousProbe)
}

// TestProbe_EmptyCommand_DoesNotDetect is the defence in depth behind
// OverrideableCoverageRule. A run step with no command at all is schema-valid,
// and until that rule learned about the preinstalled lifecycle it reached the
// run handler, which executes `sh -c ""` — exit 0, a successful detection from
// a command that never ran, and an arrow marked Ready with nothing verified.
// The validator rejects the manifest now; a probe must also never fail open
// into "already installed" if anything ever gets past it.
func TestProbe_EmptyCommand_DoesNotDetect(t *testing.T) {
	w := newTestWizard(t)

	err := w.Probe(context.Background(), newTestReq(
		domainstep.NewRunStep("detect", "", false, "5s", true),
	))

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrVacuousProbe)
}

// TestProbe_EmptyCommandAfterGoodStep_DoesNotDetect: the guard inspects every
// step up front, so a probe cannot pass its verifying steps and then coast
// through an empty one.
func TestProbe_EmptyCommandAfterGoodStep_DoesNotDetect(t *testing.T) {
	w := newTestWizard(t)
	marker := filepath.Join(t.TempDir(), "ran")

	err := w.Probe(context.Background(), newTestReq(
		domainstep.NewRunStep("first", "touch "+marker, false, "5s", true),
		domainstep.NewRunStep("second", "", false, "5s", true),
	))

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrVacuousProbe)
	assert.NoFileExists(t, marker, "the empty step is rejected before any step runs")
}

func TestProbe_AllStepsSucceed_Detects(t *testing.T) {
	w := newTestWizard(t)
	req := newTestReq(
		domainstep.NewRunStep("first", "true", false, "5s", true),
		domainstep.NewRunStep("second", "echo found", false, "5s", true),
	)

	assert.NoError(t, w.Probe(context.Background(), req))
}

// TestProbe_FailingStep_DoesNotDetect: a probe answers a question, so
// exit_on_failure has no say — the first failure is the answer, and no later
// step runs to contradict it.
func TestProbe_FailingStep_DoesNotDetect(t *testing.T) {
	w := newTestWizard(t)
	marker := filepath.Join(t.TempDir(), "ran")
	req := newTestReq(
		domainstep.NewRunStep("missing", "false", false, "5s", false),
		domainstep.NewRunStep("after", "touch "+marker, false, "5s", false),
	)

	err := w.Probe(context.Background(), req)

	require.Error(t, err)
	_, statErr := os.Stat(marker)
	assert.True(t, os.IsNotExist(statErr), "no step may run after the answer is known")
}

func TestProbe_ExpandsVariables(t *testing.T) {
	w := newTestWizard(t)
	marker := filepath.Join(t.TempDir(), "marker")
	require.NoError(t, os.WriteFile(marker, []byte("x"), 0o600))

	req := newTestReq(domainstep.NewRunStep("detect", "test -f ${MARKER}", false, "5s", true))
	req.Variables = map[string]string{"MARKER": marker}

	assert.NoError(t, w.Probe(context.Background(), req))
}

func TestProbe_UnknownStepType_DoesNotDetect(t *testing.T) {
	w := newTestWizard(t)

	err := w.Probe(context.Background(), newTestReq(mocks.Step{TypeVal: "unknown"}))

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUnknownStepType)
}

func TestProbe_CancelledContext_DoesNotDetect(t *testing.T) {
	w := newTestWizard(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := w.Probe(ctx, newTestReq(domainstep.NewRunStep("echo", "echo hi", false, "5s", true)))

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

// TestProbe_AfterShutdown_Refused is why Probe exists rather than a call to
// Start with a made-up method name: IsOneShotMethod would classify a probe as a
// supervised process, and the wizard would neither refuse it here nor cancel it
// once it had begun.
func TestProbe_AfterShutdown_Refused(t *testing.T) {
	w := newTestWizard(t)
	require.NoError(t, w.Shutdown(context.Background()))

	err := w.Probe(context.Background(), newTestReq(
		domainstep.NewRunStep("detect", "true", false, "5s", true),
	))

	require.ErrorIs(t, err, ErrShuttingDown)
}

// TestProbe_ShutdownCancelsInFlight: a probe already running when Shutdown
// starts is cancelled and waited for, exactly as a one-shot lifecycle method
// would be.
func TestProbe_ShutdownCancelsInFlight(t *testing.T) {
	w := newTestWizard(t)
	errs := make(chan error, 1)
	go func() {
		errs <- w.Probe(context.Background(),
			newTestReq(domainstep.NewRunStep("sleep", "sleep 30", false, "60s", true)))
	}()

	// Give the step time to actually spawn before shutting down, so this
	// exercises cancellation rather than the refusal path above.
	time.Sleep(200 * time.Millisecond)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, w.Shutdown(shutdownCtx), "Shutdown must wait for the in-flight probe")

	select {
	case err := <-errs:
		require.Error(t, err, "a cancelled probe never detects")
	case <-time.After(5 * time.Second):
		t.Fatal("probe did not return after shutdown")
	}
}

// TestProbe_UnboundedStep_CutOffByCeiling proves maxProbeDuration is a real
// ceiling, not just a comment. A step declaring a timeout longer than the
// ceiling, on a caller context with no deadline of its own (Add's own
// request context is exactly this shape), must still be cut off at
// maxProbeDuration — not run for as long as the step's own declared timeout
// or the caller's context would otherwise allow. A probe runs synchronously
// on Add's own request goroutine, so without this ceiling a slow or
// unbounded manifest-supplied step would hold that request open
// indefinitely.
func TestProbe_UnboundedStep_CutOffByCeiling(t *testing.T) {
	w := newTestWizard(t)
	start := time.Now()

	err := w.Probe(context.Background(),
		newTestReq(domainstep.NewRunStep("sleep", "sleep 90", false, "5m", true)))
	elapsed := time.Since(start)

	require.Error(t, err, "a step that outlives the ceiling must not report a detection")
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, elapsed, maxProbeDuration+10*time.Second,
		"the ceiling must cut the probe off near maxProbeDuration, not let it run for anywhere near its own 5m declared timeout or the 90s sleep")
	assert.GreaterOrEqual(t, elapsed, maxProbeDuration-time.Second,
		"the probe must not return suspiciously early either — it should run right up to the ceiling")
}

// A preinstalled probe runs before any workdir exists for its namespace. It
// runs in a scratch directory of its own, never the daemon's working
// directory, which is gone again once it answered.
func TestProbe_NoWorkDir_RunsInAScratchDirectory(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)
	record := filepath.Join(t.TempDir(), "where")
	w := newTestWizard(t)
	req := newTestReq(domainstep.NewRunStep("probe", "pwd > "+record+" && touch probe-ran", false, "5s", true))
	req.WorkDir = ""

	require.NoError(t, w.Probe(context.Background(), req))

	assert.NoFileExists(t, filepath.Join(cwd, "probe-ran"), "the probe never runs in the daemon's working directory")
	where, err := os.ReadFile(record) // #nosec G304 -- a temp file this test owns
	require.NoError(t, err)
	assert.NoDirExists(t, strings.TrimSpace(string(where)), "the scratch directory is removed")
}

func TestStart_RunUIStaticEmitsSurfaceThenClosesWhenTheRunEnds(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "dist"), 0o755))
	req := newTestReq(domainstep.NewRunStep("keepalive", "echo hi", false, "5s", true).
		WithUI(domainstep.UIOptions{Static: "./dist"}))
	req.WorkDir = dir

	rec := runSync(context.Background(), newTestWizard(t), req)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	require.Len(t, rec.Surfaces, 1)
	assert.Equal(t, domainRuntime.SurfaceModeStatic, rec.Surfaces[0].Mode)
	assert.True(t, rec.Surfaces[0].Ready)
	assert.Equal(t, 1, rec.SurfacesClosed)
}

func TestStart_RunUIClosesBeforeTheNextStepRuns(t *testing.T) {
	req := newTestReq(
		domainstep.NewRunStep("chat", "echo hi", false, "5s", true).WithUI(domainstep.UIOptions{}),
		domainstep.NewRunStep("after", "echo after", false, "5s", true),
	)
	req.Variables = map[string]string{domain.VarArrowUIListen: "/run/x.sock"}

	rec := runSync(context.Background(), newTestWizard(t), req)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0, 1}, rec.Completed)
	assert.Equal(t, 1, rec.SurfacesClosed)
}
