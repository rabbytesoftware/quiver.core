package settle

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestHandover_HasBegun(
	t *testing.T,
) {
	tests := map[string]handoverCase{
		"Core left":    {leaving, true, 0},
		"nobody waits": {givingUp, true, 0},
		"Core goes on": {goingOn, false, handoverTimeout},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			synctest.Test(t, tc.check)
		})
	}
}

type handoverCase struct {
	moment func(
		h *handover,
		giveUp context.CancelFunc,
	)
	want   bool
	waited time.Duration
}

func (c handoverCase) check(
	t *testing.T,
) {
	ctx, giveUp := context.WithCancel(t.Context())
	defer giveUp()
	h, began := newHandover(), time.Now()
	c.moment(h, giveUp)

	assert.Equal(t, c.want, h.hasBegun(ctx))
	assert.Equal(t, c.waited, time.Since(began))
}

func leaving(
	h *handover,
	_ context.CancelFunc,
) {
	h.leave()
	h.leave()
}

func givingUp(
	_ *handover,
	giveUp context.CancelFunc,
) {
	giveUp()
}

func goingOn(
	*handover,
	context.CancelFunc,
) {
}

func TestHandover_IsDecided(
	t *testing.T,
) {
	h := newHandover()
	assert.True(t, h.isDecided(rollingRow), "nothing was adopted")

	h.adopted(rollingRow, "c1")

	assert.False(t, h.isDecided(rollingRow))
	assert.True(t, h.isDecided(domain.Namespace("github.com/user/another@stable")))
	h.answer()
	assert.True(t, h.isDecided(rollingRow))
	h.adopted(rollingRow, "")
	assert.False(t, h.isDecided(rollingRow), "nobody knows what runs")
}
