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

func TestNew(
	t *testing.T,
) {
	w, err := New(nil, testExtractMaxBytes)
	require.NoError(t, err)
	require.NotNil(t, w)
	assert.Implements(t, (*Wizard)(nil), w)
}

func TestStart_EmptySteps(
	t *testing.T,
) {
	w := newTestWizard(t)
	rec := runSync(context.Background(), w, newTestReq())

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Empty(t, rec.Started)
	assert.Empty(t, rec.Completed)
	assert.Empty(t, rec.Failed)
}

func TestStart_SingleRunStep(
	t *testing.T,
) {
	w := newTestWizard(t)
	s := domainstep.NewRunStep("echo", "echo hello", false, "5s", true)

	rec := runSync(context.Background(), w, newTestReq(s))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Started)
	assert.Equal(t, []int{0}, rec.Completed)
	assert.Empty(t, rec.Failed)
}

func TestWizard_Shutdown_ItsTimeIsOver_StillEndsWhatRunsAndAdmitsNobody(
	t *testing.T,
) {
	w := newTestWizard(t)
	install := waitingRequest()
	install.Method = domain.MethodInstall
	run := w.Start(t.Context(), install)
	awaitProgram(run, 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.Contains(t, []error{nil, context.Canceled}, w.Shutdown(ctx))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, collectEvents(run).Outcome)
	assert.ErrorIs(t, w.Probe(t.Context(), waitingRequest()), ErrShuttingDown)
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

func TestWizard_IsTaken_AnyProgramThatHasTheNumber(
	t *testing.T,
) {
	w := newTestWizard(t)

	assert.True(t, w.IsTaken(os.Getpid()))
	assert.False(t, w.IsTaken(0))
}

// ─── Probe ───────────────────────────────────────────────────────────────────

func TestProbe_DetectsOnlyWhatEveryStepFinds(
	t *testing.T,
) {
	found := domainstep.NewRunStep("first", "exit 0", false, "5s", true)
	tests := map[string]struct {
		steps []domainstep.Step
		want  error
	}{
		"every step succeeds": {[]domainstep.Step{found, domainstep.NewRunStep("second", "echo found", false, "5s", true)}, nil},
		"no steps":            {nil, ErrVacuousProbe},
		"an unknown step":     {[]domainstep.Step{mocks.Step{TypeVal: "unknown"}}, ErrUnknownStepType},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.ErrorIs(t, newTestWizard(t).Probe(t.Context(), newTestReq(tc.steps...)), tc.want)
		})
	}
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
		e.Answer(nil)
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

func TestWizard_EndProcess_EndsIt(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := newTestReq(newAwaiting(t).step)
	req.Method = domain.MethodExecute
	run := w.Start(t.Context(), req)

	process := awaitProgram(run, 1)
	assert.True(t, w.IsSameProcess(process.ProcessID))
	require.NoError(t, w.EndProcess(context.Background(), process))

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, collectEvents(run).Outcome)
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

func TestStop_BeforeTheNumberIsRecorded_EndsThatProgram(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := waitingRequest()
	run := w.Start(t.Context(), req)

	rec := runSync(t.Context(), w, stopRequest(req))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.NotEqual(t, domainRuntime.ExecutionOutcomeSuccess, collectEvents(run).Outcome)
}

func TestStop_RunHasMoreSteps_NoneOfThemBegins(
	t *testing.T,
) {
	w := newTestWizard(t)
	req := waitingRequest()
	req.Steps = []domainstep.Step{
		domainstep.NewRunStep("wait", req.Steps[0].(domainstep.RunStep).Command.Resolve(""), false, "", false),
		domainstep.NewRunStep("never", "exit 0", false, "", true),
	}
	run := w.Start(t.Context(), req)
	first := awaitProgram(run, 1)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, runSync(t.Context(), w, stopRequest(req)).Outcome)

	for ev := range run.Events() {
		ev.Answer(nil)
		assert.NotEqual(t, EventKindStepStarted, ev.Kind)
		if ev.Kind != EventKindPID {
			continue
		}
		assert.Equal(t, first.FirstOne(), ev.Process.FirstOne(), "only another process of the same program is told")
	}
	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, run.Outcome())
}

func TestStop_WizardWasShutDown_IsCancelled(
	t *testing.T,
) {
	w := newTestWizard(t)
	require.NoError(t, w.Shutdown(t.Context()))

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, runSync(t.Context(), w, stopRequest(RunRequest{})).Outcome)
}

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
	assert.False(t, w.IsSameProcess(program.process))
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

func TestWizard_Recognise_AnothersIsFreedOnlyWhenTheNumberWasTakenAfterItWasSaved(
	t *testing.T,
) {
	child := startWaiter(t, os.Args[0])
	saved := time.Unix(1_000_000, 0)
	before, later := saved.Add(-time.Hour), saved.Add(time.Hour)
	tests := map[string]struct {
		began time.Time
		since time.Time
		want  Recognition
	}{
		"nothing happened":                      {before, before, RecognitionStranger},
		"the clock was set forward":             {later, before, RecognitionStranger},
		"the machine was restarted":             {later, later, RecognitionNobody},
		"it was restarted and the clock is set": {later.Add(time.Hour), later.Add(time.Hour), RecognitionNobody},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			w := newTestWizard(t).(*wizard)
			w.runtime = mocks.Clocked{Runtime: w.runtime, Began: tc.began, Since: tc.since}

			_, got := w.Recognise(t.Context(), RecogniseRequest{PID: child.process.PID, WorkDir: t.TempDir(), Before: saved})

			assert.Equal(t, tc.want, got)
		})
	}
}

func TestWizard_Recognise_ByWhenItBeganAndWhatIsItsOwn(
	t *testing.T,
) {
	w := newTestWizard(t)
	child := startWaiter(t, os.Args[0])
	pid := child.process.PID
	own, other, now := filepath.Dir(os.Args[0]), t.TempDir(), time.Now()
	earlier := now.Add(-time.Hour)
	tests := map[string]struct {
		request RecogniseRequest
		want    Recognition
	}{
		"the arrow's, from before":        {RecogniseRequest{PID: pid, WorkDir: own, Before: now}, RecognitionArrow},
		"the arrow's, but it began later": {RecogniseRequest{PID: pid, WorkDir: own, Before: earlier}, RecognitionStranger},
		"another's, from before":          {RecogniseRequest{PID: pid, WorkDir: other, Before: now}, RecognitionStranger},
		"nobody knows when it was saved":  {RecogniseRequest{PID: pid, WorkDir: own}, RecognitionStranger},
		"nobody knows the folder":         {RecogniseRequest{PID: pid, Before: now}, RecognitionStranger},
		"nobody has the number":           {RecogniseRequest{WorkDir: own, Before: now}, RecognitionNobody},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			process, got := w.Recognise(t.Context(), tc.request)

			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.want == RecognitionArrow, process.ProcessID == child.process)
		})
	}
}
