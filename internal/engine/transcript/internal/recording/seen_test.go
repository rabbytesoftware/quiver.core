package recording

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSeen_IsTheLargestUntilItStartsAnew(
	t *testing.T,
) {
	s := &seen{}
	for _, size := range []int64{3, 7, 5} {
		s.note(size)
	}
	assert.Equal(t, int64(7), s.size())

	s.startAt(2)

	assert.Equal(t, int64(2), s.size())
}
