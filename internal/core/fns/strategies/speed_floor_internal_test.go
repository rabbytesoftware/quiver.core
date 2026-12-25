package strategies

import (
	"testing"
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
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, counting(tc.received))
		})
	}
}

func counting(
	received []int,
) []error {
	now := time.Now()
	floor := newSpeedFloor(slowest, patient, func() time.Time { return now })
	answers := make([]error, 0, len(received))
	for _, count := range received {
		now = now.Add(patient)
		answers = append(answers, floor.count(count))
	}
	return answers
}

func TestSpeedFloor_Count_SaysNothingBeforeTheLimit(
	t *testing.T,
) {
	now := time.Now()
	floor := newSpeedFloor(slowest, patient, func() time.Time { return now })

	now = now.Add(patient - 1)

	assert.NoError(t, floor.count(1))
}
