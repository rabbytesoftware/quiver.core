package recording

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopiesIn_AreThoseOfTheRunAndTheHighestCountIsLast(
	t *testing.T,
) {
	root := rootWith(t, "text")
	for _, name := range []string{
		"one.old", "one.old-x", "one.old-12", "one.old-1-x", "one.old-01-2", "one.old-1-2-3", "two.old-1-12", "one.old-10-12", "one.old-9-40",
	} {
		require.NoError(t, root.WriteFile(name, []byte("kept"), 0o600))
	}

	found, err := copiesIn(root, "one")

	require.NoError(t, err)
	want := []copied{
		{suffix: ".old-9-40", count: 9, from: 40, to: 44},
		{suffix: ".old-10-12", count: 10, from: 12, to: 16},
	}
	assert.Equal(t, want, found)
}
