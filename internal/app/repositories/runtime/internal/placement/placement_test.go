package placement_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/placement"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const ran = domain.Namespace("github.com/u/ran@stable")

var (
	errShelf   = errors.New("no home")
	errCatalog = errors.New("no disk")
)

type shelf struct {
	placed bool
	err    error
}

func (s *shelf) HasApp(
	_ context.Context,
	workdir string,
) (bool, error) {
	return s.placed && workdir == "/ran", s.err
}

type catalog struct {
	row     domain.Arrow
	getErr  error
	sendErr error
	records []*bool
}

func (c *catalog) get(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return &c.row, c.getErr
}

func (c *catalog) recordApp(
	_ context.Context,
	ns domain.Namespace,
	placed *bool,
) error {
	c.records = append(c.records, placed)
	c.row = domain.Arrow{Namespace: ns, AppPlaced: placed}
	return c.sendErr
}

func gone(
	context.Context,
	domain.Namespace,
) (*domain.Arrow, error) {
	return nil, nil
}

func ended(
	method string,
	outcome domainRuntime.ExecutionOutcome,
) placement.Run {
	return placement.Run{Namespace: ran, Method: method, WorkDir: "/ran", Outcome: outcome}
}

func TestRunEnded(
	t *testing.T,
) {
	const (
		success   = domainRuntime.ExecutionOutcomeSuccess
		failed    = domainRuntime.ExecutionOutcomeFailed
		cancelled = domainRuntime.ExecutionOutcomeCancelled
	)
	withoutApp := placement.Run{Namespace: ran, Method: domain.MethodExecute, Outcome: failed, FoundNoApp: true}
	testCases := []struct {
		name   string
		run    placement.Run
		placed bool
		before *bool
		want   []*bool
	}{
		{name: "an install that placed an app", run: ended(domain.MethodInstall, success), placed: true, want: []*bool{new(true)}},
		{name: "an install that placed none", run: ended(domain.MethodInstall, success), want: []*bool{new(false)}},
		{name: "a failed install", run: ended(domain.MethodInstall, failed)},
		{name: "a failed install over an installed app", run: ended(domain.MethodInstall, failed), before: new(true), want: []*bool{nil}},
		{name: "an update that placed an app", run: ended(domain.MethodUpdate, success), placed: true, before: new(false), want: []*bool{new(true)}},
		{name: "an update that placed none", run: ended(domain.MethodUpdate, success), before: new(true), want: []*bool{new(false)}},
		{name: "an update that changed nothing", run: ended(domain.MethodUpdate, success), placed: true, before: new(true)},
		{name: "a failed update that kept the app", run: ended(domain.MethodUpdate, failed), placed: true, before: new(true)},
		{name: "a failed update that kept an app nobody knew about", run: ended(domain.MethodUpdate, failed), placed: true},
		{name: "a failed update that lost the app", run: ended(domain.MethodUpdate, failed), before: new(true), want: []*bool{new(false)}},
		{name: "a failed update of an arrow without an app", run: ended(domain.MethodUpdate, failed), before: new(false)},
		{name: "an update cancelled after it placed the first app", run: ended(domain.MethodUpdate, cancelled), placed: true, before: new(false), want: []*bool{new(true)}},
		{name: "a start that found no app", run: withoutApp, before: new(true), want: []*bool{new(false)}},
		{name: "a start that failed for another reason", run: ended(domain.MethodExecute, failed), before: new(true)},
		{name: "an uninstall", run: ended(domain.MethodUninstall, success), before: new(true)},
		{name: "a failed uninstall that kept the app", run: ended(domain.MethodUninstall, failed), placed: true, before: new(true)},
		{name: "a failed uninstall that removed the app", run: ended(domain.MethodUninstall, failed), before: new(true), want: []*bool{new(false)}},
		{name: "a failed method of the arrow", run: ended("backup", failed), before: new(true)},
		{name: "a method of the arrow", run: ended("backup", success), before: new(true)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := &catalog{row: domain.Arrow{Namespace: ran, AppPlaced: tc.before}}

			err := placement.New(&shelf{placed: tc.placed}, rows.get, rows.recordApp).RunEnded(context.Background(), tc.run)

			require.NoError(t, err)
			assert.Equal(t, tc.want, rows.records)
		})
	}
}

func TestRunInterrupted(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		method string
		placed bool
		before *bool
		want   []*bool
	}{
		{name: "an install after the app was placed", method: domain.MethodInstall, placed: true, want: []*bool{new(true)}},
		{name: "an install before an app was placed", method: domain.MethodInstall},
		{name: "an update after the installed app was removed", method: domain.MethodUpdate, before: new(true), want: []*bool{nil}},
		{name: "an update over an install that placed none", method: domain.MethodUpdate, before: new(false), want: []*bool{nil}},
		{name: "an uninstall before the app was removed", method: domain.MethodUninstall, placed: true, before: new(true), want: []*bool{nil}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := &catalog{row: domain.Arrow{Namespace: ran, AppPlaced: tc.before}}

			err := placement.New(&shelf{placed: tc.placed}, rows.get, rows.recordApp).
				RunInterrupted(context.Background(), placement.Run{Namespace: ran, Method: tc.method, WorkDir: "/ran"})

			require.NoError(t, err)
			assert.Equal(t, tc.want, rows.records)
		})
	}
}

func TestPlacement_SaysWhatFailed(
	t *testing.T,
) {
	install := ended(domain.MethodInstall, domainRuntime.ExecutionOutcomeSuccess)
	update := ended(domain.MethodUpdate, domainRuntime.ExecutionOutcomeFailed)
	interrupted := ended(domain.MethodInstall, domainRuntime.ExecutionOutcomeCancelled)
	testCases := []struct {
		name  string
		run   placement.Run
		shelf shelf
		rows  catalog
		want  error
	}{
		{name: "the shelf after an install", run: install, shelf: shelf{err: errShelf}, want: errShelf},
		{name: "the shelf after a failed update", run: update, shelf: shelf{err: errShelf}, want: errShelf},
		{name: "the shelf after an interrupted install", run: interrupted, shelf: shelf{err: errShelf}, want: errShelf},
		{name: "reading the row after an install", run: install, rows: catalog{getErr: errCatalog}, want: errCatalog},
		{name: "reading the row after a failed update", run: update, rows: catalog{getErr: errCatalog}, want: errCatalog},
		{name: "writing the row", run: install, rows: catalog{sendErr: errCatalog}, want: errCatalog},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := placement.New(&tc.shelf, tc.rows.get, tc.rows.recordApp).RunEnded(context.Background(), tc.run)

			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestRunEnded_OfAnArrowThatIsGone_SaysSo(
	t *testing.T,
) {
	rows := &catalog{}

	err := placement.New(&shelf{}, gone, rows.recordApp).
		RunEnded(context.Background(), ended(domain.MethodInstall, domainRuntime.ExecutionOutcomeSuccess))

	require.ErrorIs(t, err, apperrors.ErrNotFound)
	assert.Empty(t, rows.records)
}

func TestPlacement_AsksTheShelfWhatAnInstallReallyPlaced(
	t *testing.T,
) {
	if runtime.GOOS != "linux" {
		t.Skip("places a desktop entry of Linux")
	}
	testCases := []struct {
		name           string
		command        string
		ended          *bool
		interrupted    *bool
		failedAnUpdate *bool
	}{
		{
			name: "an app", command: "printf '#!/bin/sh\\n' > tool && chmod +x tool",
			ended: new(true), interrupted: new(true), failedAnUpdate: new(true),
		},
		{name: "none", command: "true", ended: new(false), failedAnUpdate: new(false)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w, workdir := installing(t, tc.command)
			run := ended(domain.MethodInstall, domainRuntime.ExecutionOutcomeSuccess)
			run.WorkDir = workdir
			update := ended(domain.MethodUpdate, domainRuntime.ExecutionOutcomeFailed)
			update.WorkDir = workdir
			rows := &catalog{}
			apps := placement.New(w, rows.get, rows.recordApp)

			require.NoError(t, apps.RunEnded(context.Background(), run))
			assert.Equal(t, tc.ended, rows.row.AppPlaced)
			require.NoError(t, apps.RunEnded(context.Background(), update))
			assert.Equal(t, tc.failedAnUpdate, rows.row.AppPlaced)
			require.NoError(t, apps.RunInterrupted(context.Background(), run))
			assert.Equal(t, tc.interrupted, rows.row.AppPlaced)
		})
	}
}

func installing(
	t *testing.T,
	command string,
) (wizard.Wizard, string) {
	t.Helper()
	home := t.TempDir()
	namespaces, err := paths.NamespacesAt(home)
	require.NoError(t, err)
	workdir := filepath.Join(namespaces, filepath.FromSlash(ran.String()))
	require.NoError(t, os.MkdirAll(workdir, 0o700))
	w, err := wizard.New(nil, 0, wizard.WithSandboxHome(home))
	require.NoError(t, err)

	install := w.Start(context.Background(), wizard.RunRequest{
		Namespace: ran,
		Method:    domain.MethodInstall,
		WorkDir:   workdir,
		Variables: map[string]string{domain.VarInstallPath: workdir},
		Steps: []domainStep.Step{
			domainStep.NewRunStep("Install", command, false, "10s", true),
			domainStep.NewExposeStep(string(domain.ExposeKindDesktop), "Tool", "${INSTALL_PATH}/tool"),
		},
	})
	for event := range install.Events() {
		event.Answer(nil)
	}
	require.Equal(t, domainRuntime.ExecutionOutcomeSuccess, install.Outcome())
	return w, workdir
}
