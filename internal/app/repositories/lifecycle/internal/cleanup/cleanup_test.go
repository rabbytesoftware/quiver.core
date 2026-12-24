package cleanup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	library = domain.Namespace("github.com/acme/library@stable")
	older   = domain.Namespace("github.com/acme/library@v1.*")
	app     = domain.Namespace("github.com/acme/app@stable")
)

type stored struct {
	stage      downloadjob.Stage
	unrestored []domain.Namespace
	queueErr   error
	listErr    error
	letGo      []domain.Namespace
}

func (s *stored) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	return downloadjob.Queue{Jobs: []downloadjob.Job{{ID: "a", Namespace: app, Stage: s.stage}}}, s.queueErr
}

func (s *stored) Unrestored() []domain.Namespace {
	return s.unrestored
}

func (s *stored) List(
	context.Context,
	*bool,
) ([]models.ArrowView, error) {
	return []models.ArrowView{
		{Versions: []models.VersionView{
			{Namespace: library, Metadata: domain.Arrow{Namespace: library}},
			{Namespace: older, Metadata: domain.Arrow{Namespace: older, UserInstalled: true}},
		}},
		{Versions: []models.VersionView{{Namespace: app, Metadata: domain.Arrow{Namespace: app, UserInstalled: true}}}},
	}, s.listErr
}

func (s *stored) take(
	_ context.Context,
	dependency domain.Namespace,
) {
	s.letGo = append(s.letGo, dependency)
}

func TestLookOnce(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		before stored
		first  []domain.Namespace
		err    error
	}{
		{"nothing is half done", stored{stage: downloadjob.StageQueued}, []domain.Namespace{library}, nil},
		{"a job still installs", stored{stage: downloadjob.StageInstalling}, nil, nil},
		{"a manifest isn't put back yet", stored{unrestored: []domain.Namespace{app}}, nil, nil},
		{"the queue cannot be read", stored{queueErr: assert.AnError}, nil, assert.AnError},
		{"the library cannot be read", stored{listErr: assert.AnError}, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := tc.before
			looking := New(&now, &now, &now, now.take)

			require.ErrorIs(t, looking.LookOnce(t.Context()), tc.err)
			assert.Equal(t, tc.first, now.letGo)
			now = stored{stage: downloadjob.StageDone, letGo: now.letGo}
			require.NoError(t, looking.LookOnce(t.Context()))
			require.NoError(t, looking.LookOnce(t.Context()))

			assert.Equal(t, []domain.Namespace{library}, now.letGo)
		})
	}
}
