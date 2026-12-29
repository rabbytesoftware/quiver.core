package dto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
)

func TestCollectionDetailDTOFrom_Members_SayWhetherTheyAreAutoMade(
	t *testing.T,
) {
	detail := dto.CollectionDetailDTOFrom(&models.CollectionDetailDTO{Arrows: []models.CollectionArrowDTO{
		{Namespace: "github.com/acme/found@stable", Resolved: true, Origin: "inferred", Confidence: "medium", HostConfidence: "high"},
		{Namespace: "github.com/acme/gone@stable"},
	}})

	assert.Equal(t, []dto.CollectionArrowDTO{
		{Namespace: "github.com/acme/found@stable", Resolved: true, Origin: "inferred", Confidence: "medium", HostConfidence: "high"},
		{Namespace: "github.com/acme/gone@stable"},
	}, detail.Arrows)
}
