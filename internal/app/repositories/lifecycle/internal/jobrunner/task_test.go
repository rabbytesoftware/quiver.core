package jobrunner

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestTask_Stop_SaysWhy(
	t *testing.T,
) {
	doing, steps := newTask(t.Context(), downloadjob.Job{ID: "a"})

	steps.stop(apperrors.ErrInterrupted)

	<-doing.Done()
	assert.Equal(t, apperrors.ErrInterrupted, context.Cause(doing))
}
