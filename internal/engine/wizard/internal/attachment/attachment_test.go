package attachment_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/attachment"
)

func TestAttachment_LooksOnEveryTick_UntilTheProcessIsGone(
	t *testing.T,
) {
	ticks := make(chan time.Time)
	looks := make(chan struct{})
	alive := []bool{true, true, false}
	ended := make(chan bool, 1)
	go func() {
		ended <- attachment.Attachment(t.Context(), func() bool {
			<-looks
			running := alive[0]
			alive = alive[1:]
			return running
		}, ticks)
	}()

	looks <- struct{}{}
	ticks <- time.Time{}
	looks <- struct{}{}
	ticks <- time.Time{}
	looks <- struct{}{}

	assert.True(t, <-ended)
}

func TestAttachment_AlreadyGone_EndsAtOnce(
	t *testing.T,
) {
	assert.True(t, attachment.Attachment(t.Context(), func() bool { return false }, nil))
}

func TestAttachment_Cancelled_DoesNotSayItEnded(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.False(t, attachment.Attachment(ctx, func() bool { return true }, nil))
}
