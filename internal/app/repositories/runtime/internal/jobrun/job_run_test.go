package jobrun

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestJobRun_Wait(
	t *testing.T,
) {
	over := make(chan struct{})
	close(over)
	gone, leave := context.WithCancel(t.Context())
	leave()

	assert.NoError(t, jobRun{over: over}.wait(t.Context()))
	assert.ErrorIs(t, jobRun{over: make(chan struct{})}.wait(gone), context.Canceled)
}
