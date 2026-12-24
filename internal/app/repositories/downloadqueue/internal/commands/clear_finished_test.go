package commands

import (
	"testing"
)

func TestClearFinished_IsAlwaysAccepted(
	t *testing.T,
) {
	checkAnswers(t, ClearFinished{}, "download.cleared.local", answers{})
}

func TestClearFinished_Leaves(
	t *testing.T,
) {
	checkLeaves(t, []leavesCase{{
		"what has not ended",
		ClearFinished{},
		fullQueue(true),
		*pausedQueueOf(installingJob(), frontJob(), middleJob(), lastJob()),
	}})
}
