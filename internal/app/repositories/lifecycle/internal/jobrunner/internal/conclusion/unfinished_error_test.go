package conclusion

import (
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func TestUnfinishedError_IsNoRefusal(
	t *testing.T,
) {
	err := &unfinishedError{cause: apperrors.ErrStateViolation}

	assert.EqualError(t, err, "not finished yet: state violation")
	assert.NotErrorIs(t, err, apperrors.ErrStateViolation)
}
