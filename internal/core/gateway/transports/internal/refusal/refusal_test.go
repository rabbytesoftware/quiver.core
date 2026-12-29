package refusal

import (
	"net"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRefusal_TellsARefusalFromAFullBacklog(
	t *testing.T,
) {
	refused := &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", connectionRefused)}
	full := &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", backlogFull)}

	assert.True(t, IsRefused(refused))
	assert.False(t, IsRefused(full))
	assert.True(t, IsBacklogFull(full))
	assert.False(t, IsBacklogFull(refused))
}
