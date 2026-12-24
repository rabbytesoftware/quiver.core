package strategies

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

const (
	slowest = 100
	patient = 10 * time.Second
)

func TestSpeedFloor_Count(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		received []int
		want     []error
	}{
		{"fast enough", []int{1000, 1000, 1000}, []error{nil, nil, nil}},
		{"too slow from the start", []int{999}, []error{ErrTooSlow}},
		{"what came before does not make up for it", []int{9000, 10}, []error{nil, ErrTooSlow}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { synctest.Test(t, counting(tc.received, tc.want)) })
	}
}

func counting(
	received []int,
	want []error,
) func(t *testing.T) {
	return func(t *testing.T) {
		floor := newSpeedFloor(slowest, patient)
		answers := make([]error, 0, len(received))
		for _, count := range received {
			<-time.After(patient)
			answers = append(answers, floor.count(count))
		}
		assert.Equal(t, want, answers)
	}
}

func TestSpeedFloor_Count_SaysNothingBeforeTheLimit(
	t *testing.T,
) {
	synctest.Test(t, func(t *testing.T) {
		floor := newSpeedFloor(slowest, patient)
		<-time.After(patient - 1)
		assert.NoError(t, floor.count(1))
	})
}
