package runner_test

import (
	"bytes"
	"compress/gzip"
	"context"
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
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runner"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepdeps "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/dependencies"
)

type testRecord struct {
	Started        []int
	Completed      []int
	Failed         []int
	Printed        []models.Passage
	PIDs           []int
	Surfaces       []*domainRuntime.Surface
	SurfacesClosed int
	Notes          map[int]string
	Outcome        domainRuntime.ExecutionOutcome
}

func (r *testRecord) add(
	e models.Event,
) {
	switch e.Kind {
	case models.EventKindStepStarted:
		r.Started = append(r.Started, e.StepIndex)
	case models.EventKindStepCompleted:
		r.Completed = append(r.Completed, e.StepIndex)
		r.note(e)
	case models.EventKindStepFailed:
		r.Failed = append(r.Failed, e.StepIndex)
		r.Printed = append(r.Printed, e.Printed)
	case models.EventKindPID:
		r.PIDs = append(r.PIDs, e.Process.PID)
	case models.EventKindSurface:
		r.Surfaces = append(r.Surfaces, e.Surface)
	case models.EventKindSurfaceClosed:
		r.SurfacesClosed++
	case models.EventKindEnded:
	}
}

func (r *testRecord) note(
	e models.Event,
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
	exec models.Execution,
) testRecord {
	var rec testRecord
	for e := range exec.Events() {
		rec.add(e)
	}
	rec.Outcome = exec.Outcome()
	return rec
}

func runSync(
	ctx context.Context,
	r runner.Runner,
	req models.RunRequest,
) testRecord {
	exec := models.NewExecution(len(req.Steps))
	go func() { exec.Finish(r.Run(ctx, req, nil, exec)) }()
	return collectEvents(exec)
}

func newRunner(
	t *testing.T,
	home string,
	depExec stepdeps.Executor,
	extractMaxBytes int64,
) runner.Runner {
	t.Helper()
	rt, err := wizrt.New(wizrt.NewTicker)
	require.NoError(t, err)
	return runner.New(rt, shelf.New(shelf.WithSandboxHome(home)), depExec, extractMaxBytes, time.Minute)
}

func newTestReq(
	steps ...domainstep.Step,
) models.RunRequest {
	return models.RunRequest{
		Namespace: "test/user/repo/arrow",
		Method:    domain.MethodInstall,
		Variables: map[string]string{},
		Steps:     steps,
		WorkDir:   os.TempDir(),
	}
}

const testExtractMaxBytes = int64(1 << 20)

func TestRun_StepTypeMismatch_NoPanic(
	t *testing.T,
) {
	r := newRunner(t, t.TempDir(), nil, testExtractMaxBytes)
	s := mocks.Step{TypeVal: domainstep.StepTypeRun, ExitOnFailureVal: true}

	assert.NotPanics(t, func() {
		rec := runSync(context.Background(), r, newTestReq(s))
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

func TestRun_ExtractAndPortableSteps_Dispatched(
	t *testing.T,
) {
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

	for _, kind := range kinds {
		t.Run(kind.name, func(
			t *testing.T,
		) {
			outcome, dir := unpack(t, kind.step, kind.file, kind.data, testExtractMaxBytes)
			tooBig, _ := unpack(t, kind.step, kind.file, kind.data, 4)

			assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, outcome)
			assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, tooBig, "over the ceiling")
			data, err := os.ReadFile(filepath.Join(dir, "bin", "tool"))
			require.NoError(t, err)
			assert.Equal(t, kind.want, string(data))
		})
	}
}

func unpack(
	t *testing.T,
	s domainstep.Step,
	file string,
	data []byte,
	maxBytes int64,
) (domainRuntime.ExecutionOutcome, string) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, file), data, 0o600))
	req := newTestReq(s)
	req.WorkDir = dir

	rec := runSync(context.Background(), newRunner(t, t.TempDir(), nil, maxBytes), req)
	return rec.Outcome, dir
}

func TestRun_UnknownStepType_Continue(
	t *testing.T,
) {
	r := newRunner(t, t.TempDir(), nil, testExtractMaxBytes)
	rec := runSync(context.Background(), r, newTestReq(mocks.Step{TypeVal: "unknown"}))

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Failed)
}

func TestRun_UnknownStepType_ExitOnFailure(
	t *testing.T,
) {
	r := newRunner(t, t.TempDir(), nil, testExtractMaxBytes)
	s := mocks.Step{TypeVal: "unknown", ExitOnFailureVal: true}

	rec := runSync(context.Background(), r, newTestReq(s))

	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Failed)
}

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

func endOfLine() string {
	if goruntime.GOOS == "windows" {
		return "\r\n"
	}
	return "\n"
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

func TestRun_RunStep_EmitsPIDEvent(
	t *testing.T,
) {
	r := newRunner(t, t.TempDir(), nil, testExtractMaxBytes)
	s := domainstep.NewRunStep("echo", "echo hello", false, "5s", true)

	rec := runSync(context.Background(), r, newTestReq(s))

	require.Len(t, rec.PIDs, 1, "should emit exactly one PID event")
	assert.Greater(t, rec.PIDs[0], 0)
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

func TestRun_WithDepExecutor_InvokedOnDependenciesStep(
	t *testing.T,
) {
	called := false
	r := newRunner(t, t.TempDir(), func(
		_ context.Context,
		_ wizstep.Request,
		_ domainstep.DependenciesStep,
	) error {
		called = true
		return nil
	}, testExtractMaxBytes)

	dep := domainstep.NewDependenciesStep("test")
	rec := runSync(context.Background(), r, models.RunRequest{
		Namespace: "github.com/test/arrow",
		Method:    "_install",
		Steps:     []domainstep.Step{dep},
	})

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.True(t, called)
}

func TestRun_RunUIStaticEmitsSurfaceThenClosesWhenTheRunEnds(
	t *testing.T,
) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "dist"), 0o755))
	req := newTestReq(domainstep.NewRunStep("keepalive", "echo hi", false, "5s", true).
		WithUI(domainstep.UIOptions{Static: "./dist"}))
	req.WorkDir = dir

	rec := runSync(context.Background(), newRunner(t, t.TempDir(), nil, testExtractMaxBytes), req)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	require.Len(t, rec.Surfaces, 1)
	assert.Equal(t, domainRuntime.SurfaceModeStatic, rec.Surfaces[0].Mode)
	assert.True(t, rec.Surfaces[0].Ready)
	assert.Equal(t, 1, rec.SurfacesClosed)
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

type exposeSandbox struct {
	home string
	bin  string
	r    runner.Runner
}

func newExposeSandbox(
	t *testing.T,
) exposeSandbox {
	t.Helper()
	if goruntime.GOOS == "windows" {
		t.Skip("exposes command folders on the user Path instead of symlinks")
	}
	home := t.TempDir()
	bin, err := paths.BinAt(home)
	require.NoError(t, err)
	return exposeSandbox{home: home, bin: bin, r: newRunner(t, home, nil, testExtractMaxBytes)}
}

func (s exposeSandbox) emptyWorkdir(
	t *testing.T,
	ns domain.Namespace,
) string {
	t.Helper()
	nsDir, err := paths.NamespacesAt(s.home)
	require.NoError(t, err)
	dir := filepath.Join(nsDir, filepath.FromSlash(ns.String()))
	require.NoError(t, os.MkdirAll(dir, 0o750))
	return dir
}

func (s exposeSandbox) workdir(
	t *testing.T,
	ns domain.Namespace,
) string {
	t.Helper()
	dir := s.emptyWorkdir(t, ns)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tool"), []byte("#!/bin/sh\n"), 0o700))
	return dir
}

func (s exposeSandbox) run(
	ns domain.Namespace,
	method string,
	workdir string,
	steps ...domainstep.Step,
) testRecord {
	return runSync(context.Background(), s.r, models.RunRequest{Namespace: ns, Method: method, WorkDir: workdir, Steps: steps})
}

func (s exposeSandbox) link(
	t *testing.T,
	name string,
) string {
	t.Helper()
	target, err := os.Readlink(filepath.Join(s.bin, name))
	require.NoError(t, err)
	return target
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

func TestRun_UnexposeStep_RemovesOnlyThisWorkdirsEntries(
	t *testing.T,
) {
	s := newExposeSandbox(t)
	v1 := domain.Namespace("github.com/acme/tool@v1")
	v2 := domain.Namespace("github.com/acme/tool@v2")
	wd1 := s.workdir(t, v1)
	wd2 := s.workdir(t, v2)
	expose := domainstep.NewExposeStep("cli", "tool", "${INSTALL_PATH}/tool")
	s.run(v1, domain.MethodInstall, wd1, expose)
	s.run(v2, domain.MethodInstall, wd2, expose)
	require.Equal(t, filepath.Join(wd2, "tool"), s.link(t, "tool"))

	rec := s.run(v1, domain.MethodUninstall, wd1, domainstep.NewUnexposeStep())

	assert.Equal(t, []int{0}, rec.Completed)
	assert.Equal(t, filepath.Join(wd2, "tool"), s.link(t, "tool"))

	rec = s.run(v2, domain.MethodUninstall, wd2, domainstep.NewUnexposeStep())

	assert.Equal(t, []int{0}, rec.Completed)
	_, err := os.Lstat(filepath.Join(s.bin, "tool"))
	assert.True(t, os.IsNotExist(err))
}

func TestRun_UnexposeStep_OutsideTheNamespacesFails(
	t *testing.T,
) {
	s := newExposeSandbox(t)

	rec := s.run("github.com/acme/tool@v1", domain.MethodUninstall, t.TempDir(), domainstep.NewUnexposeStep())

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, rec.Outcome)
	assert.Equal(t, []int{0}, rec.Failed)
}

func TestRun_RunStepNamingTheAppStartsTheExposedExecutable(
	t *testing.T,
) {
	s := newExposeSandbox(t)
	ns := domain.Namespace("github.com/acme/tool@v1")
	wd := s.emptyWorkdir(t, ns)
	out := filepath.Join(wd, "ran")
	app := filepath.Join(wd, "app")
	require.NoError(t, os.WriteFile(app, []byte("#!/bin/sh\necho started > \""+out+"\"\n"), 0o700))
	start := domainstep.NewRunStep("Start", `exec "${ARROW_APP}"`, false, "10s", true)

	missing := s.run(ns, domain.MethodExecute, wd, start)
	assert.Equal(t, domainRuntime.ExecutionOutcomeFailed, missing.Outcome, "no recorded app fails the start instead of running an empty command")
	assert.NoFileExists(t, out)

	require.NoError(t, os.WriteFile(filepath.Join(wd, ".quiver-app"), []byte(app+"\n"), 0o600))
	started := s.run(ns, domain.MethodExecute, wd, start)
	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, started.Outcome)
	assert.FileExists(t, out)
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

func TestRun_SignalStep_ReachesTheTarget(
	t *testing.T,
) {
	exec := models.NewExecution(2)
	reached := &recordingTarget{}
	stop := domainstep.NewSignalStep("stop", domainstep.SignalKindGraceful, "", true)

	outcome := newRunner(t, t.TempDir(), nil, testExtractMaxBytes).Run(t.Context(), newTestReq(stop), reached, exec)

	assert.Equal(t, domainRuntime.ExecutionOutcomeSuccess, outcome)
	assert.Equal(t, domainstep.SignalKindGraceful, reached.kind)
}

type recordingTarget struct {
	kind domainstep.SignalKind
}

func (r *recordingTarget) Signal(
	_ context.Context,
	kind domainstep.SignalKind,
	_ time.Duration,
) error {
	r.kind = kind
	return nil
}
