//go:build windows

package job

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMembers_Numbers_OnlyWhatWasListed(
	t *testing.T,
) {
	tests := map[string]struct {
		count uint32
		want  int
	}{
		"nobody":                {0, 0},
		"two":                   {2, 2},
		"more than fit in here": {listed + 1, listed},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			m := &members{assigned: tc.count, count: tc.count}

			assert.Len(t, m.numbers(), tc.want)
		})
	}
}
