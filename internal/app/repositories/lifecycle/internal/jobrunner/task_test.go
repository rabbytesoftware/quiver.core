package jobrunner

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestTask_IsForOneJob(
	t *testing.T,
) {
	_, one := newTask(t.Context(), downloadjob.Job{ID: "a", Namespace: "github.com/acme/a@v1"})
	defer one.stop(nil)
	none := (*task)(nil)

	assert.True(t, one.isFor("a"))
	assert.False(t, one.isFor("b"))
	assert.False(t, none.isFor("a"))
}

func TestTask_Stop_SaysWhy(
	t *testing.T,
) {
	doing, one := newTask(t.Context(), downloadjob.Job{ID: "a"})

	one.stop(apperrors.ErrInterrupted)

	<-doing.Done()
	assert.Equal(t, apperrors.ErrInterrupted, context.Cause(doing))
}
