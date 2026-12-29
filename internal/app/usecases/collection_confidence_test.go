package usecases

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	ucmocks "github.com/rabbytesoftware/quiver.core/internal/app/usecases/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

func autoMadeFor(
	platform domain.OS,
) *domain.Arrow {
	return &domain.Arrow{ArrowMeta: domain.ArrowMeta{Generator: &domain.ArrowGenerator{
		Name: "fletcher/1", Confidence: "medium",
		Platforms: map[domain.OS]assessment.Assessment{platform: {Confidence: "high"}},
	}}}
}

func answering(
	manifest *domain.Arrow,
	err error,
) func(
	ctx context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return func(
		context.Context,
		domain.Namespace,
	) (*domain.Arrow, error) {
		return manifest, err
	}
}

func TestGet_Members_SayWhetherTheyAreAutoMade(
	t *testing.T,
) {
	const member = domain.Namespace("github.com/user/app@stable")
	elsewhere := slices.DeleteFunc(domain.AllOS(), func(
		os domain.OS,
	) bool {
		return os == domain.CurrentOS()
	})[0]
	extending := domain.Extending{
		Extends:    &domain.Extends{Arrow: "github.com/user/parent", Type: "theme"},
		Extensions: []domain.ExtensionType{{Key: "addon", Label: "Addon", Plural: "Addons"}},
	}
	tests := []struct {
		name     string
		manifest *domain.Arrow
		err      error
		want     models.CollectionArrowDTO
	}{
		{"declared", &domain.Arrow{}, nil, models.CollectionArrowDTO{Namespace: member, Resolved: true, Origin: "declared"}},
		{
			"auto-made, with a build for this computer", autoMadeFor(domain.CurrentOS()), nil,
			models.CollectionArrowDTO{Namespace: member, Resolved: true, Origin: "inferred", Confidence: "medium", HostConfidence: "high"},
		},
		{
			"auto-made, without a build for this computer", autoMadeFor(elsewhere), nil,
			models.CollectionArrowDTO{Namespace: member, Resolved: true, Origin: "inferred", Confidence: "medium"},
		},
		{
			"an extension that takes extensions", &domain.Arrow{Extending: extending}, nil,
			models.CollectionArrowDTO{Extending: extending, Namespace: member, Resolved: true, Origin: "declared"},
		},
		{"couldn't be read", nil, apperrors.ErrFetchFailed, models.CollectionArrowDTO{Namespace: member}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			arrows := &ucmocks.MockArrow{ResolveFoundManifestFn: answering(tt.manifest, tt.err)}
			repo := &mockQuiverRepo{getResult: &domain.Collection{Arrows: []domain.CollectionArrow{{Namespace: member}}}}

			detail, err := NewCollectionUsecase(repo, arrows, nil, nil).Get(t.Context(), "github.com/acme/all@v1")

			require.NoError(t, err)
			assert.Equal(t, []models.CollectionArrowDTO{tt.want}, detail.Arrows)
		})
	}
}
