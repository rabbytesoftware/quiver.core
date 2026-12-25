package naming

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/core/paths"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

const (
	library = domain.Namespace("github.com/acme/library@stable")
	app     = domain.Namespace("github.com/acme/app@stable")
)

type folders struct {
	home string
	err  error
}

func (f folders) WorkDirPath(
	_ context.Context,
	ns domain.Namespace,
) (string, error) {
	root, err := paths.NamespacesAt(f.home)
	return filepath.Join(root, filepath.FromSlash(ns.String())), errors.Join(f.err, err)
}

func (f folders) install(
	t *testing.T,
	w wizard.Wizard,
	ns domain.Namespace,
) {
	t.Helper()
	folder, err := f.WorkDirPath(t.Context(), ns)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(folder, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "tool"), []byte(ns), 0o700))
	exec := w.Start(t.Context(), wizard.RunRequest{
		Namespace: ns, Method: domain.MethodInstall, WorkDir: folder,
		Steps: []step.Step{step.NewExposeStep(string(domain.ExposeKindCLI), "tool", "tool")},
	})
	<-exec.Done()
}

func (f folders) owner(
	t *testing.T,
) string {
	t.Helper()
	bin, err := paths.BinAt(f.home)
	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(bin, "tool"))
	require.NoError(t, err)
	return string(content)
}

func TestNames_AreGivenUpAndTakenBack(
	t *testing.T,
) {
	home := folders{home: t.TempDir()}
	w, err := wizard.New(nil, 1, wizard.WithSandboxHome(home.home))
	require.NoError(t, err)
	naming := New(w, home)
	home.install(t, w, library)
	home.install(t, w, app)
	require.Equal(t, library.String(), home.owner(t))

	require.NoError(t, naming.YieldNames(t.Context(), library))
	home.install(t, w, app)
	require.Equal(t, app.String(), home.owner(t))
	require.NoError(t, naming.RegainNames(t.Context(), library, []domain.Namespace{app}))

	assert.Equal(t, library.String(), home.owner(t))
}

func TestNames_WhatFails(
	t *testing.T,
) {
	w, err := wizard.New(nil, 1, wizard.WithSandboxHome(t.TempDir()))
	require.NoError(t, err)
	elsewhere, unknown := New(w, folders{home: t.TempDir()}), New(w, folders{home: t.TempDir(), err: assert.AnError})

	require.Error(t, elsewhere.YieldNames(t.Context(), library))
	require.Error(t, elsewhere.RegainNames(t.Context(), library, nil))
	require.ErrorIs(t, unknown.YieldNames(t.Context(), library), assert.AnError)
	require.ErrorIs(t, unknown.RegainNames(t.Context(), library, []domain.Namespace{app}), assert.AnError)
	require.NoError(t, w.Shutdown(t.Context()))
	require.ErrorIs(t, elsewhere.YieldNames(t.Context(), library), apperrors.ErrInterrupted)
}

func TestNames_AreGivenUpWhateverIsLeftOfTheFolder(
	t *testing.T,
) {
	testCases := map[string]func(
		folder string,
	) error{
		"nothing": os.RemoveAll,
		"half": func(
			folder string,
		) error {
			return os.Remove(filepath.Join(folder, "tool"))
		},
	}
	for name, remove := range testCases {
		t.Run(name, func(t *testing.T) {
			home := folders{home: t.TempDir()}
			w, err := wizard.New(nil, 1, wizard.WithSandboxHome(home.home))
			require.NoError(t, err)
			naming := New(w, home)
			home.install(t, w, library)
			require.NoError(t, naming.YieldNames(t.Context(), library))
			home.install(t, w, app)
			folder, err := home.WorkDirPath(t.Context(), app)
			require.NoError(t, err)
			require.NoError(t, remove(folder))

			require.NoError(t, naming.YieldNames(t.Context(), app))
			require.NoError(t, naming.RegainNames(t.Context(), library, nil))

			assert.Equal(t, library.String(), home.owner(t))
		})
	}
}

func TestNames_OfWhatWasNeverThereLeaveNoFolder(
	t *testing.T,
) {
	home := folders{home: t.TempDir()}
	w, err := wizard.New(nil, 1, wizard.WithSandboxHome(home.home))
	require.NoError(t, err)

	require.NoError(t, New(w, home).YieldNames(t.Context(), library))

	folder, err := home.WorkDirPath(t.Context(), library)
	require.NoError(t, err)
	assert.NoDirExists(t, folder)
}
