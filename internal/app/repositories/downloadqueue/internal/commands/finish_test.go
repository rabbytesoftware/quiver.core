package commands

import (
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func failure() downloadjob.Ending {
	return downloadjob.Ending{
		Outcome: downloadjob.StageFailed, Code: "download_failed", Message: "no", Detail: map[string]any{"url": "u"},
	}
}

func TestFinish_WhatHasNotEnded(
	t *testing.T,
) {
	checkAnswers(t, Finish{ID: "a", Ending: failure(), History: historyKept}, "download.finished.local", answers{
		finished: apperrors.ErrDownloadFinished,
	})
	checkUnknownJob(t, Finish{ID: "a"})
}

func TestFinish_AStageOfALaterVersion_CanStillEnd(
	t *testing.T,
) {
	require.NoError(t, Finish{ID: "a"}.Validate(queueOfJobs(jobAt("a", "unpacking"))))
}

func TestFinish_Leaves(
	t *testing.T,
) {
	checkLeaves(t, []leavesCase{{
		"only so many that ended",
		Finish{ID: "i", Ending: failure(), Progress: progressOf(100), At: finishedAt(), History: 1},
		fullQueue(false),
		*queueOfJobs(frontJob(), middleJob(), lastJob(), endedJob("i", failure(), progressOf(100))),
	}, {
		"nothing it still waits for",
		Finish{ID: "i", Ending: failure(), Progress: progressOf(100), At: finishedAt(), History: 1},
		queueOfJobs(waitingForItsApp()),
		*queueOfJobs(endedJob("i", failure(), progressOf(100))),
	}})
}
