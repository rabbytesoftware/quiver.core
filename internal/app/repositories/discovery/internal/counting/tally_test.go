package counting_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/discovery/internal/counting"
)

func TestTally_StartsAtNothing(
	t *testing.T,
) {
	var counted counting.Counters

	assert.Equal(t, counting.Tally{}, counted.Read())
}
