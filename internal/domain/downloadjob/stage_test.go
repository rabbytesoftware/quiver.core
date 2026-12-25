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
		downloadjob.StageDownloading: {downloadjob.StageQueued, downloadjob.StageDownloading, downloadjob.StageInstalling},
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

func TestStage_WaitingFinishedAndKnown(
	t *testing.T,
) {
	testCases := []struct {
		stage    downloadjob.Stage
		waiting  bool
		finished bool
		known    bool
	}{
		{downloadjob.StageQueued, true, false, true},
		{downloadjob.StageDownloading, true, false, true},
		{downloadjob.StageInstalling, false, false, true},
		{downloadjob.StageDone, false, true, true},
		{downloadjob.StageFailed, false, true, true},
		{downloadjob.StageCancelled, false, true, true},
		{"unpacking", false, false, false},
	}
	for _, tc := range testCases {
		t.Run(string(tc.stage), func(t *testing.T) {
			assert.Equal(t, tc.waiting, tc.stage.Waiting())
			assert.Equal(t, tc.finished, tc.stage.Finished())
			assert.Equal(t, tc.known, tc.stage.Known())
		})
	}
}
