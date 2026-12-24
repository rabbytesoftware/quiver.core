package extension_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/extension"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestFound_IsInstalled(
	t *testing.T,
) {
	found := extension.Found{Installed: []domain.Namespace{jira}}

	assert.True(t, found.IsInstalled(jira))
	assert.False(t, found.IsInstalled(crowbar))
	assert.False(t, extension.Found{}.IsInstalled(jira))
}
