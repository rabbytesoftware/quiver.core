package extension_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/extension"
)

func TestFound_NothingToFind(
	t *testing.T,
) {
	found, err := extension.Find(t.Context(), &library{}, manifests{parents: acceptingCrowbar()}, &index{}, models.SearchQuery{Text: "x", Extends: crowbar})

	require.NoError(t, err)
	assert.Equal(t, extension.Found{}, found)
}
