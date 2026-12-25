package arrow_test

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	arrowRepo "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestMarkDropped_TheMarkGoesWhenAnotherArrowNamesTheDependency(
	t *testing.T,
) {
	const library = domain.Namespace("github.com/acme/library@stable")
	const app = domain.Namespace("github.com/acme/app@stable")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	axArrow := newTestAsynxArrow(t)
	cat, err := arrowRepo.New(db, axArrow, &mocks.Vault{}, &mocks.Manifold{}, nil)
	require.NoError(t, err)
	_, err = axArrow.SendWait(t.Context(), arrowcmds.AddArrow{Namespace: library})
	require.NoError(t, err)

	require.NoError(t, cat.MarkDropped(t.Context(), library))
	dropped, err := cat.Get(t.Context(), library)
	require.NoError(t, err)
	naming := domain.Target{Tools: []domain.DependencyEdge{{Namespace: library}}}
	_, err = axArrow.SendWait(t.Context(), arrowcmds.AddArrow{
		Namespace: app, InstalledAt: time.Unix(1, 0), Targets: map[domain.OS]domain.Target{domain.CurrentOS(): naming},
	})
	require.NoError(t, err)
	axArrow.WaitPublish()
	kept, err := cat.Get(t.Context(), library)

	require.NoError(t, err)
	assert.True(t, dropped.Dropped)
	assert.False(t, kept.Dropped)
}
