package moving

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestGiveUpOn(
	t *testing.T,
) {
	gone := fmt.Errorf("read: %w", apperrors.ErrReleaseMoved)

	assert.Equal(t, &AbandonedError{cause: gone}, GiveUpOn(gone))
	assert.Equal(t, apperrors.ErrFetchFailed, GiveUpOn(apperrors.ErrFetchFailed))
}
