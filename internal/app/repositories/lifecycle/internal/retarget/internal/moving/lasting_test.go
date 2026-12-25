package moving

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestIsLasting(
	t *testing.T,
) {
	assert.True(t, isLasting(fmt.Errorf("read: %w", apperrors.ErrReleaseMoved)))
	assert.False(t, isLasting(apperrors.ErrFetchFailed))
}
