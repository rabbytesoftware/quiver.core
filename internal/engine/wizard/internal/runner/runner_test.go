package runner

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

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

func TestRun_RunStep_EmitsPIDEvent(
	t *testing.T,
) {
	r := newRunner(t, t.TempDir(), nil, testExtractMaxBytes)
	s := domainstep.NewRunStep("echo", "echo hello", false, "5s", true)

	rec := runSync(context.Background(), r, newTestReq(s))

	require.Len(t, rec.PIDs, 1, "should emit exactly one PID event")
	assert.Greater(t, rec.PIDs[0], 0)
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

func TestPatienceOf_OnlyExecuteWaitsWithoutAnEnd(
	t *testing.T,
) {
	steps := &runner{patience: time.Minute}

	assert.Zero(t, steps.patienceOf(domain.MethodExecute))
	for _, method := range []string{domain.MethodInstall, domain.MethodUpdate, domain.MethodUninstall, domain.MethodStop, "backup", ""} {
		assert.Equal(t, time.Minute, steps.patienceOf(method), method)
	}
}

func TestDesktopOf_IsWhatThePlanWillPlace(
	t *testing.T,
) {
	steps := []domainstep.Step{
		domainstep.NewRunStep("install", "echo", false, "", true),
		domainstep.NewExposeStep(string(domain.ExposeKindDesktop), "App", "app.exe"),
		domainstep.NewExposeStep(string(domain.ExposeKindCLI), "app", "app"),
	}

	assert.Equal(t, []domain.ExposeEntry{{Name: "App", Path: "app.exe"}}, desktopOf(steps))
	assert.Empty(t, desktopOf(steps[:1]))
}
