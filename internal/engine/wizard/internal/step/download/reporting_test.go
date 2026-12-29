package download

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func TestReporting_AFewTimesASecond(
	t *testing.T,
) {
	synctest.Test(t, func(
		t *testing.T,
	) {
		said := 0
		report := reporting(wizstep.Request{Emit: func(models.Event) { said++ }})

		for received := range 1000 {
			report(received + 1)
			time.Sleep(time.Millisecond)
		}

		assert.Equal(t, 4, said)
	})
}

func TestReporting_AnotherPlace_IsSaidAtOnce(
	t *testing.T,
) {
	said := 0
	report := reporting(wizstep.Request{Emit: func(models.Event) { said++ }})

	for _, received := range []int{5, 7, 7, 7} {
		report(received)
	}

	assert.Equal(t, 3, said)
}

func TestReporting_NobodyListens(
	t *testing.T,
) {
	assert.NotPanics(t, func() { reporting(wizstep.Request{})(1) })
}
