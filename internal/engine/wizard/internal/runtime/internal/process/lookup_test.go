package process

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLookupOf_OnlyAPIDTheSystemCanGive(
	t *testing.T,
) {
	testCases := []struct {
		name string
		pid  int
		want int32
	}{
		{name: "a pid", pid: 4242, want: 4242},
		{name: "negative", pid: -1},
		{name: "too large", pid: math.MaxInt32 + 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lookupOf(tc.pid).Pid)
		})
	}
}
