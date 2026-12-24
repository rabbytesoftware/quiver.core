package transcript

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestKey_Slot_IsSharedByTheRunsOfOneMethod(
	t *testing.T,
) {
	owner := domain.Namespace("github.com/user/repo@stable")
	first := Key{Owner: owner, Method: "_execute", Run: "run-1"}
	second := Key{Owner: owner, Method: "_execute", Run: "run-2"}
	another := Key{Owner: owner, Method: "backup", Run: "run-1"}

	assert.Equal(t, first.slot(), second.slot())
	assert.NotEqual(t, first.slot(), another.slot())
}
