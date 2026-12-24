package cleanup

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestDependenciesOf(
	t *testing.T,
) {
	arrow := models.ArrowView{Versions: []models.VersionView{
		{Namespace: older},
		{Namespace: app, Metadata: domain.Arrow{UserInstalled: true}},
		{Namespace: library},
	}}

	assert.Equal(t, []domain.Namespace{older, library}, dependenciesOf(arrow))
	assert.Empty(t, dependenciesOf(models.ArrowView{}))
}
