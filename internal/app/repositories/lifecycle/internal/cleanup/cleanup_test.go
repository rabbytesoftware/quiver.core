package cleanup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

const (
	library = domain.Namespace("github.com/acme/library@stable")
	older   = domain.Namespace("github.com/acme/library@v1.*")
	app     = domain.Namespace("github.com/acme/app@stable")
	gone    = domain.Namespace("github.com/acme/gone@stable")
)

type stored struct {
	stage      downloadjob.Stage
	unrestored []domain.Namespace
	kept       domain.Available
	queueErr   error
	listErr    error
	named      map[domain.OS]domain.Target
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
			{Namespace: library, Metadata: domain.Arrow{Dropped: true}},
			{Namespace: older},
		}},
		{Versions: []models.VersionView{{
			Namespace: app,
			Metadata:  domain.Arrow{Resolved: domain.Resolved{Ref: "v1", Commit: "c1"}, Targets: s.named},
		}}},
	}, s.listErr
}

func (s *stored) take(
	_ context.Context,
	dependency domain.Namespace,
	isNamed IsNamedFn,
) {
	s.letGo, s.isNamed = append(s.letGo, dependency), isNamed
}

func (s *stored) cleanup() *Cleanup {
	return New(s, s, s, s.take, domain.OSLinuxAMD64)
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
		{"a manifest of an arrow that is gone", stored{unrestored: []domain.Namespace{gone}, kept: installed}, []domain.Namespace{library}, nil},
		{"the queue cannot be read", stored{queueErr: assert.AnError}, nil, assert.AnError},
		{"the library cannot be read", stored{listErr: assert.AnError}, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			now := tc.before
			looking := now.cleanup()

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
	naming := domain.Target{Tools: []domain.DependencyEdge{{Namespace: library}}}
	testCases := []struct {
		name  string
		named map[domain.OS]domain.Target
		want  bool
	}{
		{"nothing names it", nil, false},
		{"an arrow names it", map[domain.OS]domain.Target{domain.OSLinuxAMD64: naming}, true},
		{"an arrow names it for another system", map[domain.OS]domain.Target{domain.OSWindowsAMD64: naming}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := stored{named: tc.named}
			require.NoError(t, rows.cleanup().LookOnce(t.Context()))

			named, err := rows.isNamed(t.Context())

			require.NoError(t, err)
			assert.Equal(t, tc.want, named)
			rows.listErr = assert.AnError
			_, err = rows.isNamed(t.Context())
			require.ErrorIs(t, err, assert.AnError)
		})
	}
}
