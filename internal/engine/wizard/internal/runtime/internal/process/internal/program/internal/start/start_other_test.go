//go:build darwin || windows

package start

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsSame_Table(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		saved string
		seen  string
		want  bool
	}{
		{name: "equal times", saved: "1700000000123", seen: "1700000000123", want: true},
		{name: "one millisecond apart", saved: "1700000000123", seen: "1700000000124"},
		{name: "nothing saved", saved: "", seen: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsSame(tc.saved, tc.seen))
		})
	}
}
