package meter_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/downloadqueue/internal/meter"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const interval = 250 * time.Millisecond

type clock struct {
	at time.Time
}

func (c *clock) now() time.Time {
	return c.at
}

func (c *clock) pass(
	d time.Duration,
) {
	c.at = c.at.Add(d)
}

func newMeter() (meter.Meter, *clock) {
	watch := &clock{at: time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)}
	return meter.New(interval, watch.now), watch
}

func received(
	bytes int64,
	total *int64,
) downloadjob.Progress {
	return downloadjob.Progress{Files: 1, Received: bytes, Total: total}
}

func TestMeter_Due_OnlyAtItsInterval(
	t *testing.T,
) {
	m, watch := newMeter()
	total := int64(1000)

	m.Record("a", received(100, &total))
	_, due := m.Due("a")
	assert.False(t, due)

	watch.pass(interval)
	m.Record("a", received(200, &total))
	got, due := m.Due("a")
	assert.True(t, due)
	assert.Equal(t, downloadjob.Progress{Files: 1, Received: 200, Total: &total, Rate: 400, ETASeconds: new(int64(2))}, got)

	_, due = m.Due("a")
	assert.False(t, due)

	watch.pass(interval)
	m.Record("a", received(400, &total))
	got, _ = m.Due("a")
	assert.Equal(t, downloadjob.Progress{Files: 1, Received: 400, Total: &total, Rate: 520, ETASeconds: new(int64(2))}, got)
}

func TestMeter_Due_WithoutATotalOrARate(
	t *testing.T,
) {
	m, watch := newMeter()
	total := int64(1000)
	m.Record("unsized", received(0, nil))
	m.Record("still", received(100, &total))
	m.Record("restarted", received(100, &total))
	watch.pass(interval)
	m.Record("unsized", received(100, nil))
	m.Record("restarted", received(0, &total))

	got, _ := m.Due("unsized")
	assert.Equal(t, downloadjob.Progress{Files: 1, Received: 100, Rate: 400}, got)
	got, _ = m.Due("still")
	assert.Equal(t, received(100, &total), got)
	got, _ = m.Due("restarted")
	assert.Equal(t, received(0, &total), got)
	_, due := m.Due("unknown")
	assert.False(t, due)
}

func TestMeter_Rest_ForgetsTheSpeedAndKeepsTheBytes(
	t *testing.T,
) {
	m, watch := newMeter()
	m.Record("a", received(100, nil))
	watch.pass(time.Hour)

	m.Rest("a")
	m.Rest("unknown")
	m.Record("a", received(100, nil))
	_, due := m.Due("a")
	assert.False(t, due)
	watch.pass(interval)
	m.Record("a", received(200, nil))
	got, _ := m.Due("a")

	assert.Equal(t, downloadjob.Progress{Files: 1, Received: 200, Rate: 400}, got)
}

func TestMeter_Record_TellsWhenTheSizeChanged(
	t *testing.T,
) {
	m, _ := newMeter()
	steps := []struct {
		name     string
		progress downloadjob.Progress
		want     bool
	}{
		{"the first count of files", received(0, nil), true},
		{"more bytes", received(10, nil), false},
		{"a total", received(10, new(int64(100))), true},
		{"the same total", received(20, new(int64(100))), false},
		{"another total", received(20, new(int64(120))), true},
		{"another file", downloadjob.Progress{Files: 2, Received: 20, Total: new(int64(120))}, true},
		{"no total any more", downloadjob.Progress{Files: 2, Received: 20}, true},
	}
	for _, step := range steps {
		assert.Equal(t, step.want, m.Record("a", step.progress), step.name)
	}
}

func TestMeter_Overlay_ShowsWhatItKnowsOfUnfinishedJobs(
	t *testing.T,
) {
	m, _ := newMeter()
	total := int64(100)
	stored := downloadjob.Job{ID: "stored", Stage: downloadjob.StageQueued, Files: 3, Received: 7, Total: &total}
	known := downloadjob.Job{ID: "known", Stage: downloadjob.StageDownloading}
	done := downloadjob.Job{ID: "done", Stage: downloadjob.StageDone, Files: 1, Received: 100, Total: &total}
	m.Record("known", received(50, &total))
	m.Record("done", received(1, nil))

	got := m.Overlay(downloadjob.Queue{Paused: true, Jobs: []downloadjob.Job{known, stored, done}})

	shown := known
	shown.Files, shown.Received, shown.Total = 1, 50, &total
	assert.Equal(t, downloadjob.Queue{Paused: true, Jobs: []downloadjob.Job{shown, stored, done}}, got)
	assert.Equal(t, received(50, &total), m.Of(known))
	assert.Equal(t, downloadjob.Progress{Files: 3, Received: 7, Total: &total}, m.Of(stored))
}

func TestMeter_Forget_LeavesWhatIsStored(
	t *testing.T,
) {
	m, watch := newMeter()
	job := downloadjob.Job{ID: "a", Files: 1, Received: 100}
	m.Record("a", received(40, nil))
	m.Record("b", received(40, nil))
	watch.pass(interval)

	m.Forget("a")
	m.Forget("unknown")

	assert.Equal(t, received(100, nil), m.Of(job))
	_, due := m.Due("a")
	assert.False(t, due)
	_, due = m.Due("b")
	assert.True(t, due)
}

func TestMeter_WithoutAnInterval_StillNeedsTimeToPass(
	t *testing.T,
) {
	watch := &clock{at: time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)}
	m := meter.New(0, watch.now)

	m.Record("a", received(100, nil))
	_, due := m.Due("a")

	assert.False(t, due)
}

func TestMeter_Stalled_TellsEachJobOnceUntilItMovesAgain(
	t *testing.T,
) {
	m, watch := newMeter()
	total := int64(1000)
	assert.False(t, m.Moves())
	m.Record("stuck", received(100, &total))
	watch.pass(interval)
	m.Record("stuck", received(200, &total))
	m.Due("stuck")
	watch.pass(2 * time.Second)
	m.Record("moving", received(1, nil))
	assert.Empty(t, m.Stalled())

	watch.pass(time.Second)
	assert.Equal(t, map[string]downloadjob.Progress{"stuck": received(200, &total)}, m.Stalled())
	assert.Empty(t, m.Stalled())
	assert.True(t, m.Moves())
	m.Rest("moving")
	assert.False(t, m.Moves())

	m.Record("stuck", received(200, &total))
	_, due := m.Due("stuck")
	assert.False(t, due, "no byte came")
	watch.pass(time.Second)
	m.Record("stuck", received(600, &total))
	again, due := m.Due("stuck")
	assert.True(t, due)
	assert.Equal(t, int64(100), again.Rate, "400 bytes in the 4 seconds since the last ones; the speed before doesn't count")
}

func TestMeter_APieceNowAndThen_HasASpeedAtEachPiece(
	t *testing.T,
) {
	m, watch := newMeter()
	m.Record("slow", received(0, nil))
	rates := []int64{}
	for piece := range int64(3) {
		watch.pass(3 * time.Second)
		assert.Len(t, m.Stalled(), 1)
		watch.pass(time.Second)
		m.Record("slow", received((piece+1)*400, nil))
		now, due := m.Due("slow")
		assert.True(t, due)
		rates = append(rates, now.Rate)
	}

	assert.Equal(t, []int64{100, 100, 100}, rates)
}

func TestMeter_Knows(
	t *testing.T,
) {
	m, _ := newMeter()
	assert.False(t, m.Knows("a"))
	m.Record("a", received(1, nil))
	assert.True(t, m.Knows("a"))
	m.Forget("a")
	assert.False(t, m.Knows("a"))
}
