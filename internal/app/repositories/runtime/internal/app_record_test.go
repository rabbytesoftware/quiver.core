package runtimeinternal_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimeinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/core/shutdown"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type placedApps struct {
	err         error
	ended       []placement.Run
	interrupted []placement.Run
}

func (p *placedApps) RunEnded(
	_ context.Context,
	run placement.Run,
) error {
	p.ended = append(p.ended, run)
	return p.err
}

func (p *placedApps) RunInterrupted(
	_ context.Context,
	run placement.Run,
) error {
	p.interrupted = append(p.interrupted, run)
	return p.err
}

type toldApps func()

func (tell toldApps) RunEnded(
	context.Context,
	placement.Run,
) error {
	tell()
	return nil
}

func (tell toldApps) RunInterrupted(
	context.Context,
	placement.Run,
) error {
	tell()
	return nil
}

func TestSuperviseExecution_TellsWhatARunDidToTheApp(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@v1.0.0")
	testCases := []struct {
		name string
		exec *fakeExecution
		err  error
		want placement.Run
	}{
		{
			name: "an install", exec: succeedingExecution(),
			want: placement.Run{Namespace: ns, Method: domain.MethodInstall, WorkDir: "/tmp/w", Outcome: domainRuntime.ExecutionOutcomeSuccess},
		},
		{
			name: "one that can't be recorded", exec: succeedingExecution(), err: errBoom,
			want: placement.Run{Namespace: ns, Method: domain.MethodInstall, WorkDir: "/tmp/w", Outcome: domainRuntime.ExecutionOutcomeSuccess},
		},
		{
			name: "one that found no app", exec: failingExecution(fmt.Errorf("start: %w", wizard.ErrNoApp)),
			want: placement.Run{Namespace: ns, Method: domain.MethodInstall, WorkDir: "/tmp/w", Outcome: domainRuntime.ExecutionOutcomeFailed, FoundNoApp: true},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newRetryFixture(t)
			apps := &placedApps{err: tc.err}
			f.hooks.Placement = apps
			seedInstallingRuntimeForHooks(t, f.ax, f.ns)

			f.supervise(context.Background(), tc.exec, domain.MethodInstall)

			assert.Equal(t, []placement.Run{tc.want}, apps.ended)
			assert.Nil(t, f.runtime(t).Execution, "the run ends whatever is recorded of its app")
		})
	}
}

func TestSuperviseExecution_TellsAboutTheAppAfterTheStampAndBeforeTheEnd(
	t *testing.T,
) {
	f := newRetryFixture(t)
	seedInstallingRuntimeForHooks(t, f.ax, f.ns)
	var order []string
	f.hooks.MarkInstalled = func(context.Context, domain.Namespace, time.Time) error {
		order = append(order, "stamp")
		return nil
	}
	f.hooks.Placement = toldApps(func() {
		order = append(order, "app while "+string(f.runtime(t).State))
	})

	f.supervise(context.Background(), succeedingExecution(), domain.MethodInstall)

	assert.Equal(t, []string{"stamp", "app while installing"}, order)
}

func TestSuperviseExecution_SupersededRun_TellsNothing(
	t *testing.T,
) {
	f := newRetryFixture(t)
	apps := &placedApps{}
	f.hooks.Placement = apps
	_, err := f.ax.Send(context.Background(), commands.BeginInstall{Namespace: f.ns, ExecutionID: "another run"})
	require.NoError(t, err)

	f.supervise(context.Background(), succeedingExecution(), domain.MethodInstall)

	assert.Empty(t, apps.ended)
}

func TestRecoverTransients_TellsWhatAnInterruptedRunLeft(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@v1.0.0")
	testCases := []struct {
		name string
		err  error
		run  domainRuntime.ArrowRuntime
		want []placement.Run
	}{
		{name: "an install", run: cutOff(domain.ArrowStateInstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "an update", run: cutOff(domain.ArrowStateUpdating), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "an uninstall", run: cutOff(domain.ArrowStateUninstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "one that can't be recorded", err: errBoom, run: cutOff(domain.ArrowStateInstalling), want: []placement.Run{{Namespace: ns, Method: "cut off", WorkDir: "/tmp/w"}}},
		{name: "a stop", run: cutOff(domain.ArrowStateStopping)},
		{name: "a start", run: cutOff(domain.ArrowStateRunning)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ax := newTestAsynxRuntime(t)
			_, err := ax.Send(context.Background(), seedRow{row: tc.run})
			require.NoError(t, err)
			apps := &placedApps{err: tc.err}

			runtimeinternal.RecoverTransients(
				context.Background(),
				func(context.Context) ([]models.ArrowView, error) { return []models.ArrowView{makeArrowView(ns)}, nil },
				func(context.Context) ([]domain.Namespace, error) { return nil, nil },
				ax,
				&mocks.Wizard{},
				runtimeinternal.WithHooks(runtimeinternal.CatalogHooks{Placement: apps, Drains: shutdown.NewGroup()}),
			)

			got, err := ax.Get(context.Background(), ns.String())
			require.NoError(t, err)
			assert.Equal(t, tc.want, apps.interrupted)
			assert.Nil(t, got.Execution, "the row is recovered whatever is recorded of its app")
		})
	}
}

func cutOff(
	state domain.ArrowState,
) domainRuntime.ArrowRuntime {
	return domainRuntime.ArrowRuntime{
		Ref:       "github.com/user/repo@v1.0.0",
		State:     state,
		Execution: &domainRuntime.Execution{ID: "cut", Method: "cut off", WorkDir: "/tmp/w"},
	}
}

type seedRow struct {
	row domainRuntime.ArrowRuntime
}

func (c seedRow) AggregateID() string {
	return c.row.Ref.String()
}

func (c seedRow) EventName() string {
	return "runtime.seeded." + c.row.Ref.String()
}

func (c seedRow) ShouldSnapshot() bool {
	return true
}

func (c seedRow) Validate(
	*domainRuntime.ArrowRuntime,
) error {
	return nil
}

func (c seedRow) EmitEvent(
	*domainRuntime.ArrowRuntime,
) domainRuntime.ArrowRuntime {
	return c.row
}
