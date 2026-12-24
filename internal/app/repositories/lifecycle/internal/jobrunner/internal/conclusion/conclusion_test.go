package conclusion

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

type fakeQueue struct {
	finished []string
}

func (q *fakeQueue) Finish(
	_ context.Context,
	id string,
	_ downloadjob.Ending,
) error {
	q.finished = append(q.finished, id)
	return nil
}

type fakeFinisher struct {
	err error
}

func (f fakeFinisher) Finish(
	context.Context,
	downloadjob.Job,
) error {
	return f.err
}

func TestDone(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		finishers map[downloadjob.Verb]Finisher
		want      error
	}{
		{"nothing is left to do", nil, nil},
		{"it is done", map[downloadjob.Verb]Finisher{downloadjob.VerbInstall: fakeFinisher{}}, nil},
		{"what it marks is gone", map[downloadjob.Verb]Finisher{downloadjob.VerbInstall: fakeFinisher{err: apperrors.ErrNotFound}}, nil},
		{"it isn't done yet", map[downloadjob.Verb]Finisher{downloadjob.VerbInstall: fakeFinisher{err: assert.AnError}}, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			queue := &fakeQueue{}

			err := New(queue, tc.finishers).Done(t.Context(), downloadjob.Job{ID: "a", Verb: downloadjob.VerbInstall})

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, tc.want == nil, len(queue.finished) == 1)
		})
	}
}
