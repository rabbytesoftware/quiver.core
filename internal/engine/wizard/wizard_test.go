package wizard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/mocks"
)

type testRecord struct {
	Started        []int
	Completed      []int
	Failed         []int
	PIDs           []int
	Left           []domainRuntime.ProcessID
	Surfaces       []*domainRuntime.Surface
	SurfacesClosed int
	Notes          map[int]string
	Outcome        domainRuntime.ExecutionOutcome
}

func (r *testRecord) note(
	e Event,
) {
	if e.Note == "" {
		return
	}
	if r.Notes == nil {
		r.Notes = map[int]string{}
	}
	r.Notes[e.StepIndex] = e.Note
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
			rec.note(e)
		case EventKindStepFailed:
			rec.Failed = append(rec.Failed, e.StepIndex)
		case EventKindPID:
			rec.PIDs = append(rec.PIDs, e.Process.PID)
		case EventKindLeft:
			rec.Left = append(rec.Left, e.Left...)
		case EventKindSurface:
			rec.Surfaces = append(rec.Surfaces, e.Surface)
		case EventKindSurfaceClosed:
			rec.SurfacesClosed++
		case EventKindEnded:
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
	w, err := New(nil, testExtractMaxBytes)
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
	w, err := New(nil, testExtractMaxBytes)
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

func TestStart_SingleRunStep(t *testing.T) {
	w := newTestWizard(t)
	s := domainstep.NewRunStep("echo", "echo hello", false, "5s", true)

	rec := runSync(context.Background(), w, newTestReq(s))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Started)
	assert.Equal(t, []int{0}, rec.Completed)
	assert.Empty(t, rec.Failed)
}

func TestWizard_Shutdown_Empty(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	err = w.Shutdown(context.Background())
	require.NoError(t, err)
}

func TestWizard_Shutdown_CancelledContext(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = w.Shutdown(ctx)
}

func TestWizard_Shutdown_CancelsActiveExecution(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	exec := w.Start(context.Background(), newTestReq(newAwaiting(t).step))
	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			go w.Shutdown(context.Background())
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, exec.Outcome())
}

func TestWizard_Shutdown_DoesNotCancelExecuteMethodExecution(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	long := newAwaiting(t)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodExecute,
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long.step},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)
	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
			long.release(t)
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, exec.Outcome())
}

func TestWizard_Shutdown_CancelsAnExecutionThatHoldsASurface(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	long := newAwaiting(t).step.WithUI(domainstep.UIOptions{Static: "."})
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

func TestWizard_Shutdown_DoesNotCancelCustomMethodExecution(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	long := newAwaiting(t)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    "start",
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long.step},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)
	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
			long.release(t)
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, exec.Outcome())
}

func TestWizard_Shutdown_DoesNotWaitForSurvivingExecution(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)

	long := newAwaiting(t)
	req := RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodExecute,
		Variables: map[string]string{},
		Steps:     []domainstep.Step{long.step},
		WorkDir:   os.TempDir(),
	}
	exec := w.Start(context.Background(), req)

	for ev := range exec.Events() {
		if ev.Kind == EventKindPID {
			break
		}
	}

	require.NoError(t, w.Shutdown(context.Background()))

	long.release(t)
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, collectEvents(exec).Outcome)
}

func TestWizard_IsTaken_AnyProgramThatHasTheNumber(
	t *testing.T,
) {
	w := newTestWizard(t)

	assert.True(t, w.IsTaken(os.Getpid()))
	assert.False(t, w.IsTaken(0))
}

func TestWizard_New_CreatesNonNilWizard(t *testing.T) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)
	require.NotNil(t, w)
}

// ─── Probe ───────────────────────────────────────────────────────────────────

func TestProbe_NoSteps_DoesNotDetect(
	t *testing.T,
) {
	w := newTestWizard(t)

	err := w.Probe(context.Background(), newTestReq())

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrVacuousProbe)
}

func TestProbe_EmptyCommandAfterGoodStep_IsRejectedBeforeAnyStepRuns(
	t *testing.T,
) {
	w := newTestWizard(t)
	marker := filepath.Join(t.TempDir(), "ran")

	err := w.Probe(context.Background(), newTestReq(
		domainstep.NewRunStep("first", "touch "+marker, false, "5s", true),
		domainstep.NewRunStep("second", "", false, "5s", true),
	))

	assert.ErrorIs(t, err, ErrVacuousProbe)
	assert.NoFileExists(t, marker, "the empty step is rejected before any step runs")
}

func TestProbe_AllStepsSucceed_Detects(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := newTestReq(
		domainstep.NewRunStep("first", "exit 0", false, "5s", true),
		domainstep.NewRunStep("second", "echo found", false, "5s", true),
	)

	assert.NoError(t, w.Probe(context.Background(), req))
}

func TestProbe_ExpandsVariables(
	t *testing.T,
) {
	w := newTestWizard(t)
	marker := filepath.Join(t.TempDir(), "marker")
	require.NoError(t, os.WriteFile(marker, []byte("x"), 0o600))

	command := "test -f ${MARKER}"
	if goruntime.GOOS == "windows" {
		command = "type ${MARKER}"
	}
	req := newTestReq(domainstep.NewRunStep("detect", command, false, "5s", true))
	req.Variables = map[string]string{"MARKER": marker}

	assert.NoError(t, w.Probe(context.Background(), req))
}

func TestProbe_UnknownStepType_DoesNotDetect(t *testing.T) {
	w := newTestWizard(t)

	err := w.Probe(context.Background(), newTestReq(mocks.Step{TypeVal: "unknown"}))

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUnknownStepType)
}

func TestProbe_AfterShutdown_Refused(
	t *testing.T,
) {
	w := newTestWizard(t)
	require.NoError(t, w.Shutdown(context.Background()))

	err := w.Probe(context.Background(), newTestReq(
		domainstep.NewRunStep("detect", "exit 0", false, "5s", true),
	))

	require.ErrorIs(t, err, ErrShuttingDown)
}

func TestProbe_ShutdownCancelsInFlight(
	t *testing.T,
) {
	w := newTestWizard(t)
	long := newAwaiting(t)
	errs := make(chan error, 1)
	go func() { errs <- w.Probe(context.Background(), newTestReq(long.step)) }()
	long.started(t)

	require.NoError(t, w.Shutdown(context.Background()), "Shutdown must wait for the in-flight probe")

	require.Error(t, <-errs, "a cancelled probe never detects")
}

func TestPlan_ExposesTheTargetOfTheGivenOS(
	t *testing.T,
) {
	arrow := &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{Media: domain.ArrowMedia{Icon: "icon.png"}},
		Targets: map[domain.OS]domain.Target{
			domain.OSLinuxAMD64: {Expose: domain.Expose{CLI: []domain.ExposeEntry{{Name: "tool", Path: "bin/tool"}}}},
		},
	}
	run := domainstep.NewRunStep("r", "true", false, "", true)
	want := domainstep.NewExposeStep("cli", "tool", "bin/tool")
	want.MediaIcon = "icon.png"

	assert.Equal(t, []domainstep.Step{run, want}, Plan(domain.MethodInstall, arrow, domain.OSLinuxAMD64, []domainstep.Step{run}))
	assert.Equal(t, []domainstep.Step{run}, Plan(domain.MethodInstall, arrow, domain.OSDarwinARM64, []domainstep.Step{run}))
}

func TestStart_FetchChecksumMismatch_FailedEventCarriesSentinel(
	t *testing.T,
) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	fetch := domainstep.NewFetchStep("fetch", srv.URL, filepath.Join(dir, "asset"), "sha256:"+zeroDigest, "", true)
	req := newTestReq(fetch)
	req.WorkDir = dir

	var failure error
	exec := newTestWizard(t).Start(context.Background(), req)
	for e := range exec.Events() {
		if e.Kind == EventKindStepFailed {
			failure = e.Err
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, exec.Outcome())
	require.Error(t, failure)
	assert.ErrorIs(t, failure, ErrChecksumMismatch)
}

const zeroDigest = "0000000000000000000000000000000000000000000000000000000000000000"

func TestWizard_PathStatus_StaysInTheSandbox(
	t *testing.T,
) {
	if goruntime.GOOS == "windows" {
		t.Skip("exposes command folders on the user Path instead of symlinks")
	}
	home := t.TempDir()
	bin, err := paths.BinAt(home)
	require.NoError(t, err)
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
	require.NoError(t, err)

	status, err := w.PathStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, bin, status.BinDir)

	status, err = w.SetupPath(context.Background())
	require.NoError(t, err)
	assert.Equal(t, bin, status.BinDir)
	for _, f := range status.Files {
		rel, err := filepath.Rel(home, f)
		require.NoError(t, err)
		assert.NotContains(t, rel, "..")
	}
}

func TestWizard_Attach_ProcessEnds_OutcomeIsUnknown(
	t *testing.T,
) {
	ticker := newPushedTicker()
	w, err := New(nil, testExtractMaxBytes, ticker.set)
	require.NoError(t, err)
	child := startWaiter(t, os.Args[0])
	require.True(t, w.IsSameProcess(child.process))

	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process}})
	ticker.ticks <- time.Time{}
	child.quit()
	close(ticker.ticks)

	<-attached.Done()
	assert.Equal(t, testRecord{Outcome: domainRuntime.ExecutionOutcomeUnknown}, collectEvents(attached))
	assert.False(t, w.IsSameProcess(child.process))
}

func TestWizard_Attach_ProgramEnds_NamesTheBrowserThatIsLeft(
	t *testing.T,
) {
	w := newTestWizard(t)
	child, browser := startWaiter(t, os.Args[0]), startWaiter(t, os.Args[0])
	spared := []domainRuntime.ProcessID{browser.process}

	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process, Spared: spared}})
	child.quit()

	assert.Equal(t, testRecord{Left: spared, Outcome: domainRuntime.ExecutionOutcomeUnknown}, collectEvents(attached))
}

func TestWizard_Attach_AnotherProcessHasTheNumber_EndsAtOnce(
	t *testing.T,
) {
	w := newTestWizard(t)
	child := startWaiter(t, os.Args[0])

	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: domainRuntime.ProcessID{PID: child.process.PID, Birth: "another"}}})

	<-attached.Done()
	assert.Equal(t, domainRuntime.ExecutionOutcomeUnknown, attached.Outcome())
	assert.True(t, w.IsSameProcess(child.process))
}

func TestWizard_Shutdown_StopsFollowingWithoutSayingItEnded(
	t *testing.T,
) {
	ticker := newPushedTicker()
	w, err := New(nil, testExtractMaxBytes, ticker.set)
	require.NoError(t, err)
	child := startWaiter(t, os.Args[0])
	attached := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process}})
	ticker.ticks <- time.Time{}

	require.NoError(t, w.Shutdown(t.Context()))

	<-ticker.stopped
	<-attached.Done()
	_, more := <-attached.Events()
	assert.False(t, more)
	assert.Empty(t, attached.Outcome())
	late := w.Attach(t.Context(), domainRuntime.Process{Family: domainRuntime.Family{ProcessID: child.process}})
	<-late.Done()
	assert.Empty(t, late.Outcome())
	assert.True(t, w.IsSameProcess(child.process))
}

func TestWizard_EndProcess_EndsIt(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := newTestReq(newAwaiting(t).step)
	req.Method = domain.MethodExecute
	run := w.Start(t.Context(), req)

	for ev := range run.Events() {
		endOnPID(t, w, ev)
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, run.Outcome())
}

func TestWizard_Shutdown_CancelsARunBesideAnArrow(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := newTestReq(newAwaiting(t).step)
	req.Method = "backup"
	req.Beside = true
	run := w.Start(t.Context(), req)

	for ev := range run.Events() {
		if ev.Kind == EventKindPID {
			require.NoError(t, w.Shutdown(context.Background()))
		}
	}

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, run.Outcome())
}

func TestWizard_Start_EveryRunStepPrintsToTheFile(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "printed.log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	req := newTestReq(
		domainstep.NewRunStep("one", "echo one", false, "5s", true),
		domainstep.NewRunStep("two", "echo two", false, "5s", true),
	)
	req.Output = Output{File: file}

	rec := runSync(t.Context(), newTestWizard(t), req)

	require.NoError(t, file.Close())
	require.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	printed, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Regexp(t, `^one\r?\ntwo\r?\n$`, string(printed))
}

func TestWizard_Detect_FindsTheAppQuiverPlaced(
	t *testing.T,
) {
	home := t.TempDir()
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
	require.NoError(t, err)
	const opened, closed domain.Namespace = "github.com/acme/opened@v1", "github.com/acme/closed@v1"
	openedDir, openedProgram := installApp(t, w, home, opened, "Opened")
	closedDir, _ := installApp(t, w, home, closed, "Closed")
	child := startWaiter(t, openedProgram)
	desktop := []domain.ExposeEntry{{Name: "App", Path: "auto"}}

	found, err := w.Detect(t.Context(), []DetectRequest{
		{Namespace: closed, WorkDir: closedDir, Desktop: desktop},
		{Namespace: opened, WorkDir: openedDir, Desktop: desktop},
	})

	require.NoError(t, err)
	assert.Equal(t, []Detection{{Namespace: opened, Process: domainRuntime.Process{
		Family: domainRuntime.Family{ProcessID: child.process, Own: w.(*wizard).shelf.Own(t.Context(), openedDir)},
	}}}, found)

	child.quit()
	found, err = w.Detect(t.Context(), []DetectRequest{{Namespace: opened, WorkDir: openedDir, Desktop: desktop}})
	require.NoError(t, err)
	assert.Empty(t, found)

	found, err = w.Detect(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, found)
}

func TestWizard_HasApp_IsWhatAnInstallReallyPlaced(
	t *testing.T,
) {
	if goruntime.GOOS != "linux" {
		t.Skip("places a desktop entry of Linux")
	}
	const place = "printf '#!/bin/sh\\n' > tool && chmod +x tool"
	testCases := []struct {
		name    string
		command string
		want    bool
	}{
		{name: "an app", command: place, want: true},
		{name: "a file that can't be started", command: "touch tool"},
		{name: "nothing", command: "true"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			namespaces, err := paths.NamespacesAt(home)
			require.NoError(t, err)
			workdir := filepath.Join(namespaces, "github.com", "u", "tool@stable")
			require.NoError(t, os.MkdirAll(workdir, 0o700))
			w, err := New(nil, testExtractMaxBytes, WithSandboxHome(home))
			require.NoError(t, err)

			install := w.Start(context.Background(), RunRequest{
				Namespace: "github.com/u/tool@stable",
				Method:    domain.MethodInstall,
				WorkDir:   workdir,
				Variables: map[string]string{domain.VarInstallPath: workdir},
				Steps: []domainstep.Step{
					domainstep.NewRunStep("Install", tc.command, false, "10s", true),
					domainstep.NewExposeStep(string(domain.ExposeKindDesktop), "Tool", "${INSTALL_PATH}/tool"),
				},
			})
			<-install.Done()
			placed, err := w.HasApp(context.Background(), workdir)

			require.NoError(t, err)
			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, install.Outcome())
			assert.Equal(t, tc.want, placed)
		})
	}
}

func TestWizard_HasApp_OutsideAnArrowsFolder_SaysSo(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes, WithSandboxHome(t.TempDir()))
	require.NoError(t, err)

	placed, err := w.HasApp(context.Background(), t.TempDir())

	require.Error(t, err)
	assert.False(t, placed)
}
