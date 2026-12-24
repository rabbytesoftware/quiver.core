package holding_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

const app = domain.Namespace("github.com/acme/app@stable")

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

func TestSweep_KeepsWhatAJobStillNeeds(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		stages []downloadjob.Stage
		kept   bool
	}{
		{"no job", nil, false},
		{"queued", []downloadjob.Stage{downloadjob.StageQueued}, true},
		{"downloading", []downloadjob.Stage{downloadjob.StageDownloading}, true},
		{"installing", []downloadjob.Stage{downloadjob.StageInstalling}, true},
		{"failed", []downloadjob.Stage{downloadjob.StageFailed}, true},
		{"done", []downloadjob.Stage{downloadjob.StageDone}, false},
		{"cancelled", []downloadjob.Stage{downloadjob.StageCancelled}, false},
		{"done after it failed", []downloadjob.Stage{downloadjob.StageDone, downloadjob.StageFailed}, false},
		{"asked again after it was done", []downloadjob.Stage{downloadjob.StageQueued, downloadjob.StageDone}, true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			held := holding.New(root)
			require.NoError(t, os.MkdirAll(held.Folder(app), 0o750))
			var queue downloadjob.Queue
			for _, stage := range tc.stages {
				queue.Jobs = append(queue.Jobs, downloadjob.Job{Namespace: app, Holding: held.Folder(app), Stage: stage})
			}

			require.NoError(t, held.Sweep(queue))

			want := []string{}
			if tc.kept {
				want = []string{vault.FolderName(app)}
			}
			assert.Equal(t, want, namesIn(t, root))
		})
	}
}

func TestSweep_WithoutADownloadsFolder_HasNothingToDo(
	t *testing.T,
) {
	assert.NoError(t, holding.New(filepath.Join(t.TempDir(), "missing")).Sweep(downloadjob.Queue{}))
}

func TestSweep_AFileWhereTheFolderShouldBe_IsReported(
	t *testing.T,
) {
	root := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(root, nil, 0o600))

	assert.ErrorContains(t, holding.New(root).Sweep(downloadjob.Queue{}), "read the downloads folder")
}
