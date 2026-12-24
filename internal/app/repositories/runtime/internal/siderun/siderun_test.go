package siderun_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/siderun"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const ns = domain.Namespace("github.com/user/repo@stable")

var startedAt = time.Date(2026, 12, 23, 14, 2, 11, 0, time.UTC)

type printed struct {
	file   *os.File
	closed []string
}

func (p *printed) Open(
	context.Context,
	domain.Namespace,
	string,
	string,
) *os.File {
	return p.file
}

func (p *printed) LastLines(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) string {
	return method + " " + executionID + " failed\n"
}

func (p *printed) Close(
	_ context.Context,
	_ domain.Namespace,
	method string,
	executionID string,
) {
	p.closed = append(p.closed, method+" "+executionID)
}

type finished struct {
	events  chan wizard.Event
	outcome domainRuntime.ExecutionOutcome
}

func (f *finished) Events() <-chan wizard.Event {
	return f.events
}

func (f *finished) Done() <-chan struct{} {
	return nil
}

func (f *finished) Outcome() domainRuntime.ExecutionOutcome {
	return f.outcome
}

func playing(
	outcome domainRuntime.ExecutionOutcome,
	events ...wizard.Event,
) *finished {
	f := &finished{events: make(chan wizard.Event, len(events)), outcome: outcome}
	for _, evt := range events {
		f.events <- evt
	}
	close(f.events)
	return f
}

type announced struct {
	shutdown.Group
	ended chan struct{}
}

func newAnnounced() announced {
	return announced{Group: shutdown.NewGroup(), ended: make(chan struct{})}
}

func (a announced) Go(
	ctx context.Context,
	run func(ctx context.Context),
) bool {
	return a.Group.Go(ctx, func(ctx context.Context) {
		defer close(a.ended)
		run(ctx)
	})
}

func runningArrow(
	t *testing.T,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	events, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	snapshots, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	ax, err := asynx.New[domainRuntime.ArrowRuntime]().
		WithEventStore(events).
		WithSnapshotStore(snapshots).
		WithShardingOpts(asynx.ShardingOpts{Shards: 4, QueueDepth: 100}).
		Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = ax.Shutdown(context.Background()) })

	_, err = ax.SendWait(t.Context(), commands.RecordPreinstalled{Namespace: ns})
	require.NoError(t, err)
	_, err = ax.SendWait(t.Context(), commands.AdoptProcess{Namespace: ns, ExecutionID: "main", PID: 4821, StartedAt: startedAt})
	require.NoError(t, err)
	return ax
}

func beginBackup(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
	steps ...domainStep.Step,
) {
	t.Helper()
	_, err := ax.SendWait(t.Context(), commands.BeginSide{
		Namespace:   ns,
		ExecutionID: "side",
		Method:      "backup",
		Steps:       steps,
		Variables:   map[string]string{"TO": "/tmp"},
		WorkDir:     "/work",
	})
	require.NoError(t, err)
}

func TestSideRun_FollowsTheMethodToItsEnd(
	t *testing.T,
) {
	ax := runningArrow(t)
	file, err := os.Create(filepath.Join(t.TempDir(), "backup.log"))
	require.NoError(t, err)
	out := &printed{file: file}
	var asked wizard.RunRequest
	w := &mocks.Wizard{StartFn: func(
		_ context.Context,
		req wizard.RunRequest,
	) wizard.Execution {
		asked = req
		return playing(domainRuntime.ExecutionOutcomeFailed,
			wizard.Event{Kind: wizard.EventKindStepStarted},
			wizard.Event{Kind: wizard.EventKindStepCompleted, Note: "nothing to do"},
			wizard.Event{Kind: wizard.EventKindStepStarted, StepIndex: 1},
			wizard.Event{Kind: wizard.EventKindPID, PID: 91, StartedAt: startedAt},
			wizard.Event{Kind: wizard.EventKindStepFailed, StepIndex: 1, Err: os.ErrPermission},
			wizard.Event{Kind: wizard.EventKindEnded},
		)
	}}
	drains := newAnnounced()
	require.NoError(t, siderun.SideRun(ax, w, out, drains))
	first := domainStep.NewRunStep("Look", "look.sh", false, "", true)
	second := domainStep.NewRunStep("Copy", "copy.sh", false, "", true)

	beginBackup(t, ax, first, second)
	<-drains.ended

	assert.Equal(t, wizard.RunRequest{
		Namespace: ns, Method: "backup", Steps: []domainStep.Step{first, second},
		Variables: map[string]string{"TO": "/tmp"}, WorkDir: "/work", PID: 4821, Beside: true, Output: file,
	}, asked)
	got, err := ax.Get(t.Context(), ns.String())
	require.NoError(t, err)
	assert.Nil(t, got.SideRun)
	assert.Equal(t, domain.ArrowStateRunning, got.State)
	assert.Equal(t, &domainRuntime.Return{
		ExecutionID: "side", Method: "backup", Outcome: domainRuntime.ExecutionOutcomeFailed,
		Variables: map[string]string{"TO": "/tmp"},
		Steps: []domainRuntime.StepProgress{
			{Step: first, Status: domainRuntime.StepStatusCompleted, Note: new("nothing to do")},
			{Index: 1, Step: second, Status: domainRuntime.StepStatusFailed, Error: new("permission denied"), Output: "backup side failed\n"},
		},
	}, got.LastSideReturn)
	assert.Equal(t, []string{"backup side"}, out.closed)
	_, err = file.Stat()
	assert.ErrorIs(t, err, os.ErrClosed)
}

func TestSideRun_CoreIsStopping_StartsNothing(
	t *testing.T,
) {
	ax := runningArrow(t)
	started := false
	w := &mocks.Wizard{StartFn: func(
		context.Context,
		wizard.RunRequest,
	) wizard.Execution {
		started = true
		return nil
	}}
	drains := shutdown.NewGroup()
	require.NoError(t, drains.Stop(t.Context()))
	require.NoError(t, siderun.SideRun(ax, w, &printed{}, drains))

	beginBackup(t, ax)
	ax.WaitPublish()

	assert.False(t, started)
	got, err := ax.Get(t.Context(), ns.String())
	require.NoError(t, err)
	assert.Equal(t, "side", got.SideRun.ID)
}

func TestSideRun_RowIsGone_KeepsNothing(
	t *testing.T,
) {
	ax := runningArrow(t)
	proceed := make(chan struct{})
	w := &mocks.Wizard{StartFn: func(
		context.Context,
		wizard.RunRequest,
	) wizard.Execution {
		<-proceed
		return playing(domainRuntime.ExecutionOutcomeSuccess, wizard.Event{Kind: wizard.EventKindStepStarted})
	}}
	drains := newAnnounced()
	require.NoError(t, siderun.SideRun(ax, w, &printed{}, drains))
	beginBackup(t, ax)
	require.NoError(t, ax.Forget(t.Context(), ns.String()))

	close(proceed)
	<-drains.ended

	_, err := ax.Get(t.Context(), ns.String())
	assert.Error(t, err)
}

func TestSideRun_CannotListen_Fails(
	t *testing.T,
) {
	ax := runningArrow(t)
	require.NoError(t, ax.Shutdown(t.Context()))

	err := siderun.SideRun(ax, &mocks.Wizard{}, &printed{}, nil)

	require.ErrorContains(t, err, "side run: subscribe")
}

func TestSideRun_NothingCanBeRecorded_StillEnds(
	t *testing.T,
) {
	ax := runningArrow(t)
	require.NoError(t, forgetProcess(t, ax))
	var asked wizard.RunRequest
	w := &mocks.Wizard{StartFn: func(
		ctx context.Context,
		req wizard.RunRequest,
	) wizard.Execution {
		asked = req
		_ = ax.Shutdown(ctx)
		return playing(domainRuntime.ExecutionOutcomeSuccess)
	}}
	out := &printed{}
	drains := newAnnounced()
	require.NoError(t, siderun.SideRun(ax, w, out, drains))

	beginBackup(t, ax)
	<-drains.ended

	assert.Zero(t, asked.PID)
	assert.Equal(t, []string{"backup side"}, out.closed)
}

type withoutProcess struct {
	commands.RecordPreinstalled
}

func (c withoutProcess) Validate(
	*domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (c withoutProcess) EmitEvent(
	current *domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	next := *current
	next.Process = nil
	return next
}

func forgetProcess(
	t *testing.T,
	ax asynx.Asynx[domainRuntime.ArrowRuntime],
) error {
	t.Helper()
	_, err := ax.SendWait(t.Context(), withoutProcess{commands.RecordPreinstalled{Namespace: ns}})
	return err
}
