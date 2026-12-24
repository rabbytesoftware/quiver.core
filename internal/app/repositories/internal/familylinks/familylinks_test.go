package familylinks_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/internal/familylinks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

type oneFamily struct{}

func (oneFamily) ParentOf(
	context.Context,
	domain.Namespace,
) (parent domain.Namespace, linked bool, err error) {
	return "github.com/acme/server@stable", true, nil
}

func (oneFamily) ExtensionsOf(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return []domain.Namespace{"github.com/acme/maps@stable"}, nil
}

func (oneFamily) GetState(
	_ context.Context,
	ns domain.Namespace,
) (domain.ArrowState, error) {
	if ns == "" {
		return "", assert.AnError
	}
	return domain.ArrowStateInstalling, nil
}

func TestFamilyLinks_AnswersOnceItIsSet(
	t *testing.T,
) {
	links := familylinks.New()

	_, linked, err := links.ParentOf(t.Context(), "github.com/acme/maps@stable")
	require.NoError(t, err)
	assert.False(t, linked)
	none, err := links.ExtensionsOf(t.Context(), "github.com/acme/server@stable")
	require.NoError(t, err)
	assert.Empty(t, none)

	stays, err := links.StaysInstalled(t.Context(), "github.com/acme/maps@stable")
	require.NoError(t, err)
	assert.False(t, stays)

	links.Set(oneFamily{}, oneFamily{})

	parent, linked, err := links.ParentOf(t.Context(), "github.com/acme/maps@stable")
	require.NoError(t, err)
	assert.True(t, linked)
	assert.Equal(t, domain.Namespace("github.com/acme/server@stable"), parent)
	extensions, err := links.ExtensionsOf(t.Context(), "github.com/acme/server@stable")
	require.NoError(t, err)
	assert.Equal(t, []domain.Namespace{"github.com/acme/maps@stable"}, extensions)
	stays, err = links.StaysInstalled(t.Context(), "github.com/acme/maps@stable")
	require.NoError(t, err)
	assert.True(t, stays)
	_, err = links.StaysInstalled(t.Context(), "")
	assert.ErrorIs(t, err, assert.AnError)
}
