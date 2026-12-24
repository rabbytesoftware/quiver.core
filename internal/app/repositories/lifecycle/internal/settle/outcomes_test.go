package settle

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func newOutcomes() *outcomes {
	return &outcomes{listeners: map[domain.Namespace]chan error{}}
}

func TestOutcomes_TellsTheListenerOnce(
	t *testing.T,
) {
	o := newOutcomes()
	settled, stop := o.listen(rollingRow)
	defer stop()

	o.publish(rollingRow, assert.AnError)
	o.publish(rollingRow, nil)

	assert.Equal(t, assert.AnError, <-settled)
	assert.Empty(t, settled)
}

func TestOutcomes_WithoutAListener_KeepsNothing(
	t *testing.T,
) {
	o := newOutcomes()

	o.publish(rollingRow, assert.AnError)

	settled, stop := o.listen(rollingRow)
	defer stop()
	assert.Empty(t, settled)
}

func TestOutcomes_AListenerThatStopped_LeavesTheNextOneAlone(
	t *testing.T,
) {
	o := newOutcomes()
	first, stopFirst := o.listen(rollingRow)
	second, stopSecond := o.listen(rollingRow)
	stopFirst()

	o.publish(rollingRow, assert.AnError)

	assert.Empty(t, first)
	assert.Equal(t, assert.AnError, <-second)
	stopSecond()
	assert.Empty(t, o.listeners)
}
