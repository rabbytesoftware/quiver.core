package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestConstrainedDep_NamesTheRowOfEachSelector(
	t *testing.T,
) {
	changed := models.ConstrainedDep{Namespace: "github.com/acme/library", OldConstraint: "v1.*"}

	assert.Equal(t, domain.Namespace("github.com/acme/library@v1.*"), changed.Before())
	assert.Equal(t, domain.Namespace("github.com/acme/library"), changed.After())
}
