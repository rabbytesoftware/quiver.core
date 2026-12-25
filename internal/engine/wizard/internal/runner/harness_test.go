package runner

import (
	"context"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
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
	case models.EventKindLeft, models.EventKindUnended, models.EventKindEnded:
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
		e.Answer(nil)
		rec.add(e)
	}
	rec.Outcome = exec.Outcome()
	return rec
}

func runSync(
	ctx context.Context,
	r Runner,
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
) Runner {
	t.Helper()
	rt, err := wizrt.New(wizrt.NewTicker)
	require.NoError(t, err)
	sh := shelf.New(shelf.WithSandboxHome(home))
	return New(rt, sh, sh, depExec, extractMaxBytes, time.Minute)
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

func endOfLine() string {
	if goruntime.GOOS == "windows" {
		return "\r\n"
	}
	return "\n"
}

type exposeSandbox struct {
	home string
	bin  string
	r    Runner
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
