package commands

import (
	"testing"
)

func TestMove_OnlyWhatWaits(
	t *testing.T,
) {
	checkAnswers(t, Move{ID: "a"}, "download.moved.local", onlyWaiting())
	checkUnknownJob(t, Move{ID: "a"})
}

func TestMove_Leaves(
	t *testing.T,
) {
	installing, front, middle, last, done := installingJob(), frontJob(), middleJob(), lastJob(), doneJob()
	checkLeaves(t, []leavesCase{
		{"the front ends a pause", Move{ID: "c"}, fullQueue(true), *queueOfJobs(installing, last, front, middle, done)},
		{"the front moved to the front", Move{ID: "a"}, fullQueue(true), *fullQueue(false)},
		{"a place behind keeps a pause", Move{ID: "c", Position: 1}, fullQueue(true), *pausedQueueOf(installing, front, last, middle, done)},
		{"past the end", Move{ID: "a", Position: 99}, fullQueue(false), *queueOfJobs(installing, middle, last, front, done)},
		{"before the start", Move{ID: "b", Position: -1}, fullQueue(false), *queueOfJobs(installing, middle, front, last, done)},
		{"beside installing jobs only", Move{ID: "a", Position: 3}, queueOfJobs(installing, front), *queueOfJobs(installing, front)},
	})
}
