package cleanup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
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
	kept       domain.Available
	queueErr   error
	listErr    error
	getErr     error
	named      []domain.DependencyEdge
	letGo      []domain.Namespace
	isNamed    IsNamedFn
}

func (s *stored) Queue(
	context.Context,
) (downloadjob.Queue, error) {
	return downloadjob.Queue{Jobs: []downloadjob.Job{{ID: "a", Namespace: app, Stage: s.stage}}}, s.queueErr
}

func (s *stored) Unrestored() []domain.Namespace {
	return s.unrestored
}

func (s *stored) Installed(
	_ domain.Namespace,
	release domain.Available,
) *manifest.Fetched {
	if release != s.kept {
		return nil
	}
	return &manifest.Fetched{}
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
	isNamed IsNamedFn,
) {
	s.letGo, s.isNamed = append(s.letGo, dependency), isNamed
}

func (s *stored) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	if ns != app {
		return nil, apperrors.ErrNotFound
	}
	return &domain.Arrow{Resolved: domain.Resolved{Ref: "v1", Commit: "c1"}, Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {Tools: s.named}}}, s.getErr
}

func TestLookOnce(
	t *testing.T,
) {
	installed := domain.Available{Ref: "v1", Commit: "c1"}
	testCases := []struct {
		name   string
		before stored
		first  []domain.Namespace
		err    error
	}{
		{"nothing is half done", stored{stage: downloadjob.StageQueued}, []domain.Namespace{library}, nil},
		{"a job still installs", stored{stage: downloadjob.StageInstalling}, nil, nil},
		{"a manifest isn't put back yet", stored{unrestored: []domain.Namespace{app}, kept: installed}, nil, nil},
		{"a manifest of an earlier release was left", stored{unrestored: []domain.Namespace{app}}, []domain.Namespace{library}, nil},
		{"a manifest of an arrow that is gone", stored{unrestored: []domain.Namespace{older}, kept: installed}, []domain.Namespace{library}, nil},
		{"whose manifest it is cannot be read", stored{unrestored: []domain.Namespace{app}, getErr: assert.AnError}, nil, assert.AnError},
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

func TestLookOnce_WhatAManifestNamesIsKnown(
	t *testing.T,
) {
	testCases := []struct {
		name string
		rows stored
		want bool
		err  error
	}{
		{"nothing names it", stored{}, false, nil},
		{"an arrow names it", stored{named: []domain.DependencyEdge{{Namespace: library}}}, true, nil},
		{"an arrow cannot be read", stored{getErr: assert.AnError}, false, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := tc.rows
			require.NoError(t, New(&rows, &rows, &rows, rows.take).LookOnce(t.Context()))

			named, err := rows.isNamed(t.Context())

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, named)
			rows.listErr = assert.AnError
			_, err = rows.isNamed(t.Context())
			require.ErrorIs(t, err, assert.AnError)
		})
	}
}
