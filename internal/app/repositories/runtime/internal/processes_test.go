package runtimeinternal_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRecover_SavedWithoutABirth_AsksWithWhatTheRowSays(
	t *testing.T,
) {
	before := time.Now()
	m := &machine{alive: map[int]bool{arrowPID: true}}

	recoverRow(t, m, savedWithoutABirth(domain.ArrowStateRunning, domain.MethodExecute, startedSteps()))

	assert.Equal(t, arrowPID, m.request.PID)
	assert.Equal(t, "/arrow", m.request.WorkDir)
	assert.WithinRange(t, m.request.Before, before.Add(-time.Second), time.Now())
}
