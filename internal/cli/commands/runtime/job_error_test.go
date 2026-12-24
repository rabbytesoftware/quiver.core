package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestJobError_NamesTheCommandAndTheReason(
	t *testing.T,
) {
	assert.EqualError(t, jobError{subject: subject, message: "no answer"}, "install github.com/user/app: no answer")
}
