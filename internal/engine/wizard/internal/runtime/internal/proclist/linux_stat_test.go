//go:build linux

package proclist

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewStat_ReadsTheNumbers(
	t *testing.T,
) {
	fields := strings.Fields("S" + statTail)

	got, err := newStat("7", fields)
	require.NoError(t, err)
	assert.Equal(t, stat{pid: 7, parent: 1, group: 5, ticks: 250}, got)

	_, err = newStat("self", fields)
	assert.ErrorContains(t, err, "process self")
}
