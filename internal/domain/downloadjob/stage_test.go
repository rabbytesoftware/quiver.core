package downloadjob_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func reachedFrom(
	from downloadjob.Stage,
	stages []downloadjob.Stage,
) []downloadjob.Stage {
	return slices.DeleteFunc(slices.Clone(stages), func(to downloadjob.Stage) bool { return !from.CanAdvanceTo(to) })
}

func TestStage_CanAdvanceTo(
	t *testing.T,
) {
	allowed := map[downloadjob.Stage][]downloadjob.Stage{
		downloadjob.StageQueued:      {downloadjob.StageDownloading, downloadjob.StageInstalling},
		downloadjob.StageDownloading: {downloadjob.StageQueued, downloadjob.StageInstalling},
		downloadjob.StageInstalling:  {},
		downloadjob.StageDone:        {},
		downloadjob.StageFailed:      {},
		downloadjob.StageCancelled:   {},
	}
	stages := []downloadjob.Stage{
		downloadjob.StageQueued, downloadjob.StageDownloading, downloadjob.StageInstalling,
		downloadjob.StageDone, downloadjob.StageFailed, downloadjob.StageCancelled,
	}
	for _, from := range stages {
		t.Run(string(from), func(t *testing.T) {
			assert.Equal(t, allowed[from], reachedFrom(from, stages))
		})
	}
}

func TestStage_WaitingAndFinished(
	t *testing.T,
) {
	testCases := []struct {
		stage    downloadjob.Stage
		waiting  bool
		finished bool
	}{
		{downloadjob.StageQueued, true, false},
		{downloadjob.StageDownloading, true, false},
		{downloadjob.StageInstalling, false, false},
		{downloadjob.StageDone, false, true},
		{downloadjob.StageFailed, false, true},
		{downloadjob.StageCancelled, false, true},
	}
	for _, tc := range testCases {
		t.Run(string(tc.stage), func(t *testing.T) {
			assert.Equal(t, tc.waiting, tc.stage.Waiting())
			assert.Equal(t, tc.finished, tc.stage.Finished())
		})
	}
}
