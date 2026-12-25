package holding_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const (
	app   = domain.Namespace("github.com/acme/app@stable")
	other = domain.Namespace("github.com/acme/other@stable")

	writers = 16
)

func queueWith(
	queue downloadjob.Queue,
) func() (downloadjob.Queue, error) {
	return func() (downloadjob.Queue, error) { return queue, nil }
}

func emptyQueue() (downloadjob.Queue, error) {
	return downloadjob.Queue{}, nil
}

func namesIn(
	t *testing.T,
	root string,
) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestFolder_IsTheArrowsOwn(
	t *testing.T,
) {
	assert.Equal(t, filepath.Join("/held", vault.FolderName(app)), holding.New("/held").Folder(app))
}

func TestClaim_AFolderBelongsToOneJobAndOneCommit(
	t *testing.T,
) {
	held := holding.New(t.TempDir())
	job := downloadjob.Job{ID: "a", Holding: held.Folder(app), Target: domain.Available{Ref: "v1", Commit: "c1"}}

	require.NoError(t, held.Claim(job))

	owner, err := os.ReadFile(filepath.Join(job.Holding, "owner"))
	require.NoError(t, err)
	assert.Equal(t, "a c1", string(owner))
}

func TestDrop_RemovesTheFolderOfOneArrow(
	t *testing.T,
) {
	root := t.TempDir()
	held := holding.New(root)
	for _, ns := range []domain.Namespace{app, other} {
		require.NoError(t, held.Claim(downloadjob.Job{ID: "a", Holding: held.Folder(ns)}))
	}

	require.NoError(t, held.Drop(app))
	require.NoError(t, held.Drop(app))

	assert.Equal(t, []string{vault.FolderName(other)}, namesIn(t, root))
}

func TestSweep_LeavesWhatItCannotHaveMade(
	t *testing.T,
) {
	root := t.TempDir()
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "owner"), nil, 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(root, vault.FolderName(app))))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "holiday pictures"), 0o750))

	require.NoError(t, holding.New(root).Sweep(emptyQueue))

	assert.ElementsMatch(t, []string{vault.FolderName(app), "holiday pictures"}, namesIn(t, root))
	assert.Equal(t, []string{"owner"}, namesIn(t, outside))
}

func TestSweep_KeepsWhatAJobStillNeeds(
	t *testing.T,
) {
	kept := []string{vault.FolderName(app)}
	testCases := []struct {
		name   string
		stages []downloadjob.Stage
		want   []string
	}{
		{"no job", nil, []string{}},
		{"queued", []downloadjob.Stage{downloadjob.StageQueued}, kept},
		{"downloading", []downloadjob.Stage{downloadjob.StageDownloading}, kept},
		{"installing", []downloadjob.Stage{downloadjob.StageInstalling}, kept},
		{"failed", []downloadjob.Stage{downloadjob.StageFailed}, kept},
		{"done", []downloadjob.Stage{downloadjob.StageDone}, []string{}},
		{"cancelled", []downloadjob.Stage{downloadjob.StageCancelled}, []string{}},
		{"done after it failed", []downloadjob.Stage{downloadjob.StageDone, downloadjob.StageFailed}, []string{}},
		{"asked again after it was done", []downloadjob.Stage{downloadjob.StageQueued, downloadjob.StageDone}, kept},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			held := holding.New(root)
			require.NoError(t, held.Claim(downloadjob.Job{ID: "a", Holding: held.Folder(app)}))

			require.NoError(t, held.Sweep(queueWith(jobsAt(held.Folder(app), tc.stages))))

			assert.Equal(t, tc.want, namesIn(t, root))
		})
	}
}

func jobsAt(
	folder string,
	stages []downloadjob.Stage,
) (queue downloadjob.Queue) {
	for _, stage := range stages {
		queue.Jobs = append(queue.Jobs, downloadjob.Job{Namespace: app, Holding: folder, Stage: stage})
	}
	return queue
}

func TestSweep_WithoutADownloadsFolder_HasNothingToDo(
	t *testing.T,
) {
	assert.NoError(t, holding.New(filepath.Join(t.TempDir(), "missing")).Sweep(emptyQueue))
}

func TestSweep_AFileWhereTheFolderShouldBe_IsReported(
	t *testing.T,
) {
	root := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(root, nil, 0o600))

	assert.ErrorContains(t, holding.New(root).Sweep(emptyQueue), "read the downloads folder")
}

func TestSweep_WhileARequestFillsAFolder_TouchesNone(
	t *testing.T,
) {
	root := t.TempDir()
	held := holding.New(root)
	done := held.Prepare()
	require.NoError(t, held.KeepTarget(app, manifest.Fetched{}))

	require.NoError(t, held.Sweep(emptyQueue))
	kept := namesIn(t, root)
	done()
	done()
	require.NoError(t, held.Sweep(emptyQueue))

	assert.Equal(t, []string{vault.FolderName(app)}, kept)
	assert.Empty(t, namesIn(t, root))
}

func TestSweep_AQueueThatCannotBeRead_TouchesNone(
	t *testing.T,
) {
	root := t.TempDir()
	held := holding.New(root)
	require.NoError(t, held.KeepTarget(app, manifest.Fetched{}))

	err := held.Sweep(func() (downloadjob.Queue, error) { return downloadjob.Queue{}, assert.AnError })

	require.ErrorIs(t, err, assert.AnError)
	assert.Equal(t, []string{vault.FolderName(app)}, namesIn(t, root))
}

func TestKeepTarget_AskedTwiceAtTheSameTime_KeepsOne(
	t *testing.T,
) {
	held := holding.New(t.TempDir())
	release := domain.Available{Ref: "v1", Commit: "c1"}
	failures := make(chan error, writers)
	for range writers {
		go func() {
			failures <- held.KeepTarget(app, manifest.Fetched{Arrow: &domain.Arrow{Namespace: app}, Release: release})
		}()
	}

	for range writers {
		require.NoError(t, <-failures)
	}

	assert.NotNil(t, held.Target(app, release))
}
