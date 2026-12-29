//go:build darwin || windows

package process

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartsOf_OwnProcess_IsTheSameEachTime(
	t *testing.T,
) {
	pid := os.Getpid()

	first, err := startsOf(context.Background(), []int{pid})
	require.NoError(t, err)
	second, err := startsOf(context.Background(), []int{pid})
	require.NoError(t, err)

	assert.True(t, isSameStart(first[pid], second[pid]))
}

func TestIsSameStart_Table(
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
			assert.Equal(t, tc.want, isSameStart(tc.saved, tc.seen))
		})
	}
}
