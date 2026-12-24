package appwatch

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestInterval_OverrideOrSetting(
	t *testing.T,
) {
	off := time.Duration(0)

	assert.Zero(t, Interval(&off))
	assert.Equal(t, 5*time.Second, Interval(nil))
	assert.Equal(t, 3*time.Second, parsed("3s"))
	assert.Zero(t, parsed("0s"))
	assert.Equal(t, defaultInterval, parsed("often"))
	assert.Equal(t, defaultInterval, parsed("-1s"))
}
