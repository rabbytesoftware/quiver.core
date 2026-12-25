package mocks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func TestArrowSwitch_Switch(
	t *testing.T,
) {
	job := downloadjob.Job{ID: "job-1"}
	answering := &mocks.ArrowSwitch{SwitchFn: func(
		context.Context,
		domain.Namespace,
		string,
		map[string]string,
	) (downloadjob.Job, bool, error) {
		return job, true, errTest
	}}

	got, queued, err := answering.Switch(t.Context(), testNS, "nightly", nil)

	assert.Equal(t, job, got)
	assert.True(t, queued)
	assert.ErrorIs(t, err, errTest)

	got, queued, err = (&mocks.ArrowSwitch{}).Switch(t.Context(), testNS, "nightly", nil)

	assert.Equal(t, downloadjob.Job{}, got)
	assert.False(t, queued)
	assert.NoError(t, err)
}
