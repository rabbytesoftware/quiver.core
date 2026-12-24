package counting_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery/internal/counting"
)

func TestCounters_Read_CountsFromManyAtOnce(
	t *testing.T,
) {
	var counted counting.Counters
	var adding sync.WaitGroup
	for i := range 30 {
		adding.Go(func() { counted.Add(i%3 == 0) })
	}
	adding.Wait()

	assert.Equal(t, counting.Tally{Verified: 10, Skipped: 20}, counted.Read())
}

func TestCounters_Reached(
	t *testing.T,
) {
	var counted counting.Counters
	counted.Add(true)
	counted.Add(true)
	counted.Add(false)
	testCases := []struct {
		name string
		goal int
		want bool
	}{
		{name: "no goal", goal: 0},
		{name: "a goal below nothing", goal: -1},
		{name: "a goal it passed", goal: 1, want: true},
		{name: "a goal it stands at", goal: 2, want: true},
		{name: "a goal only the skipped ones would reach", goal: 3},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, counted.Reached(tc.goal))
		})
	}
}
