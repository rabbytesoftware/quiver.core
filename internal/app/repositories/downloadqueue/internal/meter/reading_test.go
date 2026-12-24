package meter

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func started() time.Time {
	return time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
}

func got(
	files int,
	bytes int64,
	total *int64,
) downloadjob.Progress {
	return downloadjob.Progress{Files: files, Received: bytes, Total: total}
}

func TestReading_With_CountsFromTheFirstReport(
	t *testing.T,
) {
	first := reading{}.with(got(1, 40, nil), started())
	next := first.with(got(1, 90, nil), started().Add(time.Second))

	assert.Equal(t, reading{progress: got(1, 40, nil), since: started(), grown: started(), base: 40}, first)
	assert.Equal(t, reading{progress: got(1, 90, nil), since: started(), grown: started().Add(time.Second), base: 40}, next)
}

func TestReading_SizedAs(
	t *testing.T,
) {
	testCases := []struct {
		name string
		now  downloadjob.Progress
		next downloadjob.Progress
		want bool
	}{
		{"more bytes", got(1, 1, nil), got(1, 2, nil), true},
		{"the same total", got(1, 1, new(int64(9))), got(1, 2, new(int64(9))), true},
		{"another total", got(1, 1, new(int64(9))), got(1, 1, new(int64(8))), false},
		{"a total at last", got(1, 1, nil), got(1, 1, new(int64(9))), false},
		{"no total any more", got(1, 1, new(int64(9))), got(1, 1, nil), false},
		{"another file", got(1, 1, nil), got(2, 1, nil), false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, reading{progress: tc.now}.sizedAs(tc.next))
		})
	}
}

func TestReading_Sampled_TheNewestSpeedCountsForAThird(
	t *testing.T,
) {
	later := started().Add(2 * time.Second)
	testCases := []struct {
		name   string
		before reading
		want   float64
	}{
		{"the first speed", reading{progress: got(1, 200, nil), since: started()}, 100},
		{"after another speed", reading{progress: got(1, 200, nil), since: started(), rate: 200}, 170},
		{"fewer bytes than before", reading{progress: got(1, 0, nil), since: started(), base: 200}, 0},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			want := reading{progress: tc.before.progress, since: later, base: tc.before.progress.Received, rate: tc.want}

			assert.Equal(t, want, tc.before.sampled(later))
		})
	}
}

func TestReading_ProgressWithRate(
	t *testing.T,
) {
	total := int64(100)
	testCases := []struct {
		name string
		now  reading
		rate int64
		eta  *int64
	}{
		{"no speed yet", reading{progress: got(1, 40, &total)}, 0, nil},
		{"no total", reading{progress: got(1, 40, nil), rate: 7}, 7, nil},
		{"rounded up", reading{progress: got(1, 40, &total), rate: 25}, 25, new(int64(3))},
		{"past its total", reading{progress: got(1, 140, &total), rate: 25}, 25, new(int64)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.now.progress
			want.Rate, want.ETASeconds = tc.rate, tc.eta

			assert.Equal(t, want, tc.now.progressWithRate())
		})
	}
}

func TestReading_Stalled_AfterAWhileWithoutBytes(
	t *testing.T,
) {
	moving := reading{}.with(got(1, 40, nil), started())
	repeated := moving.with(got(1, 40, nil), started().Add(stallLength))
	grown := moving.with(got(1, 41, nil), started().Add(stallLength))
	testCases := []struct {
		name string
		now  reading
		want bool
	}{
		{"no byte came since", moving, true},
		{"the same count was told again", repeated, true},
		{"bytes came just now", grown, false},
		{"it rests already", moving.atRest(), false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.now.stalled(started().Add(stallLength)))
			assert.False(t, tc.now.stalled(started().Add(stallLength-1)))
		})
	}
}
