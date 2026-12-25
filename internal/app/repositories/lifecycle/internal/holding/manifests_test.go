package holding_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func releaseAt(
	commit string,
) domain.Available {
	return domain.Available{Ref: "nightly", Commit: commit}
}

func manifestAt(
	commit string,
) manifest.Fetched {
	steps := step.StepList{step.NewRunStep("run", "./setup "+commit, false, "", true)}
	return manifest.Fetched{
		Arrow: &domain.Arrow{
			Namespace: app,
			ArrowMeta: domain.ArrowMeta{Name: "at " + commit},
			Targets:   map[domain.OS]domain.Target{domain.OSLinuxAMD64: {Lifecycle: domain.TargetLifecycle{Uninstall: steps}}},
		},
		Raw: []byte("name: " + commit), Filename: "arrow.yaml", Release: releaseAt(commit),
	}
}

func TestManifests_AreThereAfterARestart(
	t *testing.T,
) {
	root := t.TempDir()
	held := holding.New(root)
	require.NoError(t, held.KeepInstalled(app, manifestAt("c1")))
	require.NoError(t, held.KeepTarget(app, manifestAt("c2")))

	restarted := holding.New(root)

	installed, target := manifestAt("c1"), manifestAt("c2")
	assert.Equal(t, &installed, restarted.Installed(app, releaseAt("c1")))
	assert.Equal(t, &target, restarted.Target(app, releaseAt("c2")))
	assert.Nil(t, restarted.Installed(app, releaseAt("c2")), "a manifest of another version is not it")
	assert.Nil(t, restarted.Installed(other, releaseAt("c1")))
}

func TestManifests_OneThatCannotBeRead_IsNone(
	t *testing.T,
) {
	root := t.TempDir()
	held := holding.New(root)
	require.NoError(t, held.KeepInstalled(app, manifestAt("c1")))
	require.NoError(t, os.WriteFile(filepath.Join(root, vault.FolderName(app), "installed.json"), []byte("{"), 0o600))

	assert.Nil(t, held.Installed(app, releaseAt("c1")))
}

func TestManifests_AFolderThatCannotBeWritten_IsAFailure(
	t *testing.T,
) {
	root := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(root, nil, 0o600))

	require.ErrorIs(t, holding.New(root).KeepInstalled(app, manifestAt("c1")), apperrors.ErrDownloadFailed)
}

func TestManifests_GoWhenTheirJobIsOver(
	t *testing.T,
) {
	kept := []string{"installed.json", "owner", "target.json"}
	testCases := []struct {
		name  string
		clear func(held holding.Holding, folder string) error
		want  []string
	}{
		{"its job is queued", sweepingAt(downloadjob.StageQueued), kept},
		{"its job is downloading", sweepingAt(downloadjob.StageDownloading), kept},
		{"its job is installing", sweepingAt(downloadjob.StageInstalling), kept},
		{"its job is one of a later version", sweepingAt("verifying"), kept},
		{"its job failed, and what is installed isn't restored", sweepingAt(downloadjob.StageFailed), []string{"installed.json", "owner"}},
		{"its job failed", restoredAndSweepingAt(downloadjob.StageFailed), []string{"owner"}},
		{"its job is done", restoredAndSweepingAt(downloadjob.StageDone), nil},
		{"its job is withdrawn", func(held holding.Holding, _ string) error { return held.Drop(app) }, []string{"installed.json", "owner"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			held := holding.New(t.TempDir())
			folder := held.Folder(app)
			require.NoError(t, held.Claim(downloadjob.Job{ID: "a", Holding: folder}))
			require.NoError(t, held.KeepInstalled(app, manifestAt("c1")))
			require.NoError(t, held.KeepTarget(app, manifestAt("c2")))

			require.NoError(t, tc.clear(held, folder))

			assert.Equal(t, tc.want, leftIn(t, folder))
		})
	}
}

func sweepingAt(
	stage downloadjob.Stage,
) func(held holding.Holding, folder string) error {
	return func(held holding.Holding, folder string) error {
		return held.Sweep(queueWith(jobsAt(folder, []downloadjob.Stage{stage})))
	}
}

func restoredAndSweepingAt(
	stage downloadjob.Stage,
) func(held holding.Holding, folder string) error {
	return func(held holding.Holding, folder string) error {
		return errors.Join(held.ForgetInstalled(app), sweepingAt(stage)(held, folder))
	}
}

func leftIn(
	t *testing.T,
	folder string,
) []string {
	t.Helper()
	if _, err := os.Stat(folder); os.IsNotExist(err) {
		return nil
	}
	return namesIn(t, folder)
}

func TestManifests_WhatIsInstalledStaysUntilItIsRestored(
	t *testing.T,
) {
	held := holding.New(t.TempDir())
	first, second := manifestAt("c1"), manifestAt("c1")
	second.Arrow.Name = "left by an update that failed"
	require.NoError(t, held.KeepInstalled(app, first))

	require.NoError(t, held.KeepInstalled(app, second))

	assert.Equal(t, &first, held.Installed(app, releaseAt("c1")), "the first of a version is the one that ran")
	assert.Equal(t, []domain.Namespace{app}, held.Unrestored())
	require.NoError(t, held.KeepInstalled(app, manifestAt("c2")))
	assert.NotNil(t, held.Installed(app, releaseAt("c2")), "another version takes its place")
	require.NoError(t, held.ForgetInstalled(app))
	assert.Empty(t, held.Unrestored())
}

func TestUnrestored_LeavesOutWhatIsNotItsOwn(
	t *testing.T,
) {
	root := t.TempDir()
	held := holding.New(root)
	require.NoError(t, held.KeepInstalled(app, manifestAt("c1")))
	require.NoError(t, held.KeepInstalled(other, manifestAt("c1")))

	assert.Equal(t, []domain.Namespace{app}, held.Unrestored(), "a folder with another arrow's manifest is left alone")
}
