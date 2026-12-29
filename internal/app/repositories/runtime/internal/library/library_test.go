package library

import (
	"context"
	"errors"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	runtimecmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const (
	system = domain.OS("linux/amd64")
	editor = domain.Namespace("github.com/user/editor@stable")
)

var errBroken = errors.New("broken")

func newRows(
	t *testing.T,
	installed ...domain.Namespace,
) asynx.Asynx[domainRuntime.ArrowRuntime] {
	t.Helper()
	events, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	snapshots, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	rows, err := asynx.New[domainRuntime.ArrowRuntime]().WithEventStore(events).WithSnapshotStore(snapshots).Build()
	require.NoError(t, err)
	t.Cleanup(func() { _ = rows.Shutdown(context.Background()) })
	for _, ns := range installed {
		_, err := rows.SendWait(t.Context(), runtimecmds.RecordPreinstalled{
			Namespace:  ns,
			LastReturn: &domainRuntime.Return{Variables: map[string]string{"api": "9310"}},
		})
		require.NoError(t, err)
	}
	return rows
}

func versionOf(
	ns domain.Namespace,
	desktop []domain.ExposeEntry,
	execute ...domainStep.Step,
) models.VersionView {
	target := domain.Target{Expose: domain.Expose{Desktop: desktop}, Lifecycle: domain.TargetLifecycle{Execute: execute}}
	return models.VersionView{Namespace: ns, Metadata: domain.Arrow{Targets: map[domain.OS]domain.Target{system: target}}}
}

type folders struct {
	vault.Vault
}

func (folders) WorkDir(
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	if ns == "github.com/user/homeless@stable" {
		return "", errBroken
	}
	return "/" + ns.String(), nil
}

func TestWorkDirs_AreThoseOfInstalledAppsAPersonCanOpen(
	t *testing.T,
) {
	const tool, served, absent, homeless = domain.Namespace("github.com/user/tool@stable"),
		domain.Namespace("github.com/user/served@stable"),
		domain.Namespace("github.com/user/absent@stable"),
		domain.Namespace("github.com/user/homeless@stable")
	desktop := []domain.ExposeEntry{{Name: "App", Path: "app"}}
	run := domainStep.NewRunStep("run", "app", false, "", true)
	view := models.ArrowView{Versions: []models.VersionView{
		versionOf(editor, desktop, run),
		versionOf(tool, nil, run),
		versionOf(served, desktop, run.WithUI(domainStep.UIOptions{})),
		versionOf(absent, desktop, run),
		versionOf(homeless, desktop, run),
	}}
	apps := New(newRows(t, editor, tool, served, homeless), func(context.Context) ([]models.ArrowView, error) {
		return []models.ArrowView{view}, nil
	}, folders{}, system)

	assert.Equal(t, map[domain.Namespace]string{editor: "/" + editor.String()}, apps.WorkDirs(t.Context()))
}

func TestWorkDirs_TheCatalogCannotBeRead_AreNone(
	t *testing.T,
) {
	apps := New(newRows(t), func(context.Context) ([]models.ArrowView, error) { return nil, errBroken }, folders{}, system)

	assert.Empty(t, apps.WorkDirs(t.Context()))
}

func TestRecordOpened_AnArrowAtRest_IsShownAsRunning(
	t *testing.T,
) {
	rows := newRows(t, editor)
	apps := New(rows, nil, folders{}, system)

	apps.RecordOpened(t.Context(), editor, "/folder", wizardPkg.Program{PID: 7, StartedAt: "then"})
	apps.RecordOpened(t.Context(), editor, "/folder", wizardPkg.Program{PID: 8, StartedAt: "later"})

	row, err := rows.Get(t.Context(), editor.String())
	require.NoError(t, err)
	assert.Equal(t, domain.ArrowStateRunning, row.State)
	assert.Equal(t, 7, row.Execution.PID)
	assert.Equal(t, "then", row.Execution.StartedAt)
	assert.Equal(t, "/folder", row.Execution.WorkDir)
	assert.Equal(t, map[string]string{"api": "9310"}, row.Execution.Variables)
	assert.Empty(t, row.Execution.Steps)
}

func TestRecordOpened_ARowThatWasForgottenMeanwhile_IsNotWrittenAgain(
	t *testing.T,
) {
	rows := newRows(t, editor)
	require.NoError(t, rows.Forget(t.Context(), editor.String()))

	New(rows, nil, folders{}, system).RecordOpened(t.Context(), editor, "/folder", wizardPkg.Program{PID: 7, StartedAt: "then"})

	exists, err := rows.Exists(t.Context(), editor.String())
	require.NoError(t, err)
	assert.False(t, exists)
}
