package appwatch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
)

var errBroken = errors.New("broken")

type shelfOfApps struct {
	workDirs map[domain.Namespace]string
	opened   map[string]wizrt.Identity
	err      error
	looks    atomic.Int32
	asked    []string
	recorded map[domain.Namespace]wizrt.Identity
}

func newShelfOfApps(
	t *testing.T,
) *shelfOfApps {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return &shelfOfApps{
		workDirs: map[domain.Namespace]string{
			"a@1": place(t, folder, "a"),
			"b@1": place(t, folder, "b"),
			"c@1": filepath.Join(folder, "nothing"),
		},
		opened:   map[string]wizrt.Identity{},
		recorded: map[domain.Namespace]wizrt.Identity{},
	}
}

func place(
	t *testing.T,
	folder string,
	name string,
) string {
	t.Helper()
	path := filepath.Join(folder, name)
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	return path
}

func (s *shelfOfApps) WorkDirs(
	_ context.Context,
) map[domain.Namespace]string {
	return s.workDirs
}

func (s *shelfOfApps) RecordOpened(
	_ context.Context,
	ns domain.Namespace,
	workDir string,
	program wizrt.Identity,
) {
	if s.workDirs[ns] == workDir {
		s.recorded[ns] = program
	}
}

func (s *shelfOfApps) appOf(
	_ context.Context,
	workDir string,
) (string, error) {
	if _, err := os.Stat(workDir); err != nil {
		return "", err
	}
	return workDir, nil
}

func (s *shelfOfApps) openedFrom(
	_ context.Context,
	executables []string,
) (map[string]wizrt.Identity, error) {
	s.looks.Add(1)
	s.asked = slices.Sorted(slices.Values(executables))
	return s.opened, s.err
}

func (s *shelfOfApps) watch() *appWatch {
	return New(s.appOf, s.openedFrom).(*appWatch)
}

func TestLook_RecordsTheAppsThatAreOpen(
	t *testing.T,
) {
	apps := newShelfOfApps(t)
	program := wizrt.Identity{PID: 7, StartedAt: "then"}
	apps.opened[apps.workDirs["b@1"]] = program
	watch := apps.watch()
	watch.library = apps

	watch.LookForApps(t.Context())

	assert.Equal(t, []string{apps.workDirs["a@1"], apps.workDirs["b@1"]}, apps.asked)
	assert.Equal(t, map[domain.Namespace]wizrt.Identity{"b@1": program}, apps.recorded)
}

func TestLook_AnAppOfSeveralArrows_IsNobodys(
	t *testing.T,
) {
	apps := newShelfOfApps(t)
	apps.workDirs["b@2"], apps.workDirs["b@3"] = apps.workDirs["b@1"], apps.workDirs["b@1"]
	watch := apps.watch()
	watch.library = apps

	watch.LookForApps(t.Context())

	assert.Equal(t, []string{apps.workDirs["a@1"]}, apps.asked)
}

func TestLook_NothingToLookFor_AsksForNoPrograms(
	t *testing.T,
) {
	apps := newShelfOfApps(t)
	watch := apps.watch()

	watch.LookForApps(t.Context())
	apps.workDirs = nil
	watch.library = apps
	watch.LookForApps(t.Context())

	assert.Zero(t, apps.looks.Load())
}

func TestLook_ProgramsCannotBeListed_RecordsNothing(
	t *testing.T,
) {
	apps := newShelfOfApps(t)
	apps.err = errBroken
	watch := apps.watch()
	watch.library = apps

	watch.LookForApps(t.Context())

	assert.EqualValues(t, 1, apps.looks.Load())
	assert.Empty(t, apps.recorded)
}

func TestWatch_LooksAtOnceAndAgainUntilItIsStopped(
	t *testing.T,
) {
	apps := newShelfOfApps(t)
	synctest.Test(t, func(t *testing.T) {
		watch := apps.watch()

		watch.WatchApps(t.Context(), apps)
		assert.EqualValues(t, 1, apps.looks.Load())
		<-time.After(2*lookInterval + lookInterval/2)
		synctest.Wait()
		assert.EqualValues(t, 3, apps.looks.Load())

		require.NoError(t, watch.StopWatching(t.Context()))
		<-time.After(2 * lookInterval)
		assert.EqualValues(t, 3, apps.looks.Load())
	})
}
