package parentturn

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHold_OneThatWaitsHindersOnlyJobs(
	t *testing.T,
) {
	waiting, taken := &hold{by: leaving(server, nil), isWaiting: true}, &hold{by: leaving(server, nil)}

	assert.False(t, waiting.hinders(leaving(server, nil)))
	assert.True(t, waiting.hinders(updating(maps, server)))
	assert.True(t, taken.hinders(leaving(server, nil)))
	assert.True(t, taken.hinders(updating(maps, server)))
}
