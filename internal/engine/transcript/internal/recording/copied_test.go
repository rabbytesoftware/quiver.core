package recording

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopiesIn_AreThoseOfTheRunAndTheNewestIsLast(
	t *testing.T,
) {
	root := rootWith(t, "text")
	at := time.Unix(1000, 0)
	for name, written := range map[string]time.Time{
		"one.old": at, "one.old-x": at, "two.old-12": at, "one.old-12": at.Add(time.Hour), "one.old-40": at,
	} {
		require.NoError(t, root.WriteFile(name, []byte("kept"), 0o600))
		require.NoError(t, root.Chtimes(name, written, written))
	}

	found, err := copiesIn(root, "one")

	require.NoError(t, err)
	want := []copied{
		{suffix: ".old-40", from: 40, to: 44, at: at},
		{suffix: ".old-12", from: 12, to: 16, at: at.Add(time.Hour)},
	}
	assert.Equal(t, want, found)
}
