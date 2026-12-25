package advance

import (
	"context"
	"testing"
	"time"

	"github.com/char2cs/asynx"
	asynxModels "github.com/char2cs/asynx/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	sqlite "github.com/rabbytesoftware/quiver.core/internal/adapter/eventstore/sqlite"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowstore "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/store"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const (
	library = domain.Namespace("github.com/acme/library@stable")
	older   = domain.Namespace("github.com/acme/library@v1.*")
	server  = domain.Namespace("github.com/acme/server@stable")
	wanted  = domain.Namespace("github.com/acme/wanted@stable")
	missing = domain.Namespace("github.com/acme/missing@stable")
	unread  = domain.Namespace("github.com/acme/unread@stable")
)

type shelf struct {
	asynx.Asynx[domain.Arrow]
	arrowstore.Extensions
	refused error
}

func (s *shelf) Send(
	ctx context.Context,
	command asynxModels.Command[domain.Arrow],
) (asynxModels.Event[domain.Arrow], error) {
	if s.refused != nil {
		return asynxModels.Event[domain.Arrow]{}, s.refused
	}
	return s.Asynx.Send(ctx, command)
}

func (s *shelf) SendWait(
	ctx context.Context,
	command asynxModels.Command[domain.Arrow],
) (asynxModels.Event[domain.Arrow], error) {
	if s.refused != nil {
		return asynxModels.Event[domain.Arrow]{}, s.refused
	}
	return s.Asynx.SendWait(ctx, command)
}

func (s *shelf) Versions(
	ctx context.Context,
	bare domain.Namespace,
) (rows []domain.Arrow, err error) {
	if bare == unread.BareNamespace() {
		return nil, assert.AnError
	}
	if bare == missing.BareNamespace() {
		return []domain.Arrow{{Namespace: missing, Dropped: true}}, nil
	}
	for _, ns := range []domain.Namespace{library, older, server} {
		if ns.BareNamespace() != bare {
			continue
		}
		row, err := s.Get(ctx, ns.String())
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *shelf) dropped(
	t *testing.T,
) (marked []domain.Namespace) {
	t.Helper()
	for _, ns := range []domain.Namespace{library, older, server, wanted} {
		row, err := s.Get(t.Context(), ns.String())
		require.NoError(t, err)
		if !row.Dropped {
			continue
		}
		marked = append(marked, ns)
	}
	return marked
}

func newShelf(
	t *testing.T,
) *shelf {
	t.Helper()
	events, err := sqlite.NewEventStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, events.Close()) })
	snapshots, err := sqlite.NewSnapshotStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, snapshots.Close()) })
	axArrow, err := asynx.New[domain.Arrow]().WithEventStore(events).WithSnapshotStore(snapshots).Build()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, axArrow.Shutdown(context.Background())) })
	for _, ns := range []domain.Namespace{library, older, server, wanted} {
		_, err := axArrow.SendWait(t.Context(), arrowcmds.AddArrow{Namespace: ns, DirectInstall: ns == wanted})
		require.NoError(t, err)
	}
	return &shelf{Asynx: axArrow}
}

func TestMarkDropped(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		ns      domain.Namespace
		refused error
		want    []domain.Namespace
		err     error
	}{
		{"a dependency", library, nil, []domain.Namespace{library}, nil},
		{"what a person asked for", wanted, nil, nil, nil},
		{"what isn't there", missing, nil, nil, apperrors.ErrNotFound},
		{"a row that is written elsewhere", library, asynxModels.ErrPipelineFailed, nil, apperrors.ErrStateViolation},
		{"a store that fails", library, assert.AnError, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := newShelf(t)
			rows.refused = tc.refused
			marks := NewDropping(rows, rows, domain.OSLinuxAMD64)

			require.ErrorIs(t, marks.MarkDropped(t.Context(), tc.ns), tc.err)

			assert.Equal(t, tc.want, rows.dropped(t))
		})
	}
}

func TestMarkDropped_AMarkStaysUntilTheArrowIsNeeded(
	t *testing.T,
) {
	rows := newShelf(t)
	marks := NewDropping(rows, rows, domain.OSLinuxAMD64)
	require.NoError(t, marks.MarkDropped(t.Context(), library))
	rows.refused = assert.AnError

	require.NoError(t, marks.MarkDropped(t.Context(), library))
	require.NoError(t, marks.MarkNeeded(t.Context(), older))
	require.ErrorIs(t, marks.MarkNeeded(t.Context(), library), assert.AnError)
	require.ErrorIs(t, marks.MarkNeeded(t.Context(), missing), apperrors.ErrNotFound)

	assert.Equal(t, []domain.Namespace{library}, rows.dropped(t))
	rows.refused = nil
	require.NoError(t, marks.MarkNeeded(t.Context(), library))
	assert.Empty(t, rows.dropped(t))
}

func TestKeepNamed(
	t *testing.T,
) {
	naming := func(names ...domain.Namespace) []domain.DependencyEdge {
		edges := make([]domain.DependencyEdge, len(names))
		for i, name := range names {
			edges[i] = domain.DependencyEdge{Namespace: name}
		}
		return edges
	}
	all := []domain.Namespace{library, older, server}
	testCases := []struct {
		name    string
		target  domain.Target
		os      domain.OS
		refused error
		want    []domain.Namespace
		err     error
	}{
		{"a tool, in the version it names", domain.Target{Tools: naming(library)}, domain.OSLinuxAMD64, nil, []domain.Namespace{older, server}, nil},
		{"a tool, in any version", domain.Target{Tools: naming(library.BareNamespace())}, domain.OSLinuxAMD64, nil, []domain.Namespace{server}, nil},
		{"a service", domain.Target{Services: naming(server)}, domain.OSLinuxAMD64, nil, []domain.Namespace{library, older}, nil},
		{"on another system", domain.Target{Tools: naming(library)}, domain.OSWindowsAMD64, nil, all, nil},
		{"nothing", domain.Target{}, domain.OSLinuxAMD64, nil, all, nil},
		{"one that is gone but still listed", domain.Target{Tools: naming(missing)}, domain.OSLinuxAMD64, nil, all, nil},
		{"one that can't be read, and one more", domain.Target{Tools: naming(unread, server)}, domain.OSLinuxAMD64, nil, []domain.Namespace{library, older}, assert.AnError},
		{"a mark that can't be written", domain.Target{Tools: naming(server)}, domain.OSLinuxAMD64, assert.AnError, all, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			rows := newShelf(t)
			marks := NewDropping(rows, rows, domain.OSLinuxAMD64)
			markAll(t, marks, all)
			rows.refused = tc.refused

			err := marks.KeepNamed(t.Context(), domain.Arrow{InstalledAt: time.Unix(1, 0), Targets: map[domain.OS]domain.Target{tc.os: tc.target}})

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, rows.dropped(t))
		})
	}
}

func markAll(
	t *testing.T,
	marks *Dropping,
	all []domain.Namespace,
) {
	t.Helper()
	for _, ns := range all {
		require.NoError(t, marks.MarkDropped(t.Context(), ns))
	}
}

func TestKeepNamed_AnArrowThatIsNotInstalledNeedsNothing(
	t *testing.T,
) {
	rows := newShelf(t)
	marks := NewDropping(rows, rows, domain.OSLinuxAMD64)
	require.NoError(t, marks.MarkDropped(t.Context(), server))
	naming := domain.Target{Tools: []domain.DependencyEdge{{Namespace: server}}}

	require.NoError(t, marks.KeepNamed(t.Context(), domain.Arrow{Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: naming}}))

	assert.Equal(t, []domain.Namespace{server}, rows.dropped(t))
}
