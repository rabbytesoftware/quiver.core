package recommendationinternal_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	recommendationinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/recommendation/internal"
)

func TestHostsBusyError_SaysHowLong(
	t *testing.T,
) {
	err := &recommendationinternal.HostsBusyError{RetryAfter: time.Minute}

	assert.EqualError(t, err, "recommendation: a host asks to wait 1m0s")
}
