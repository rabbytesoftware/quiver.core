package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestVersionsOf(
	t *testing.T,
) {
	const older, newer, server = domain.Namespace("github.com/acme/library@v1"), domain.Namespace("github.com/acme/library@v2"), domain.Namespace("github.com/acme/server@v1")
	views := []models.ArrowView{
		{Versions: []models.VersionView{{Namespace: newer, Metadata: domain.Arrow{Dropped: true}}, {Namespace: older}}},
		{},
		{Versions: []models.VersionView{{Namespace: server}}},
	}

	assert.Equal(t, []domain.Arrow{{Namespace: newer, Dropped: true}, {Namespace: older}, {Namespace: server}}, models.VersionsOf(views))
	assert.Empty(t, models.VersionsOf(nil))
}
