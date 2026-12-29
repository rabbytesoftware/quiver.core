package mappers_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/mappers"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestArrowDetailDTOFrom_Nil(t *testing.T) {
	result := mappers.ArrowDetailDTOFrom(nil)
	assert.Nil(t, result)
}

func TestArrowDetailDTOFrom_MapsAllFields(t *testing.T) {
	at := time.Now().UTC()
	lastUsed := at.Add(time.Hour)
	outcome := domainRuntime.ExecutionOutcomeSuccess
	view := &models.ArrowDetailView{
		Metadata: domain.Arrow{
			Namespace: "github.com/org/repo@v1.0.0",
			ArrowMeta: domain.ArrowMeta{
				Name:        "Repo",
				Description: "desc",
				License:     "MIT",
				Tags:        []string{"t"},
			},
			Variables:     []domain.Variable{{Name: "VAR"}},
			InstalledAt:   at,
			LastUsedAt:    lastUsed,
			UserInstalled: true,
			Available:     &domain.Available{Ref: "v2.0.0", Commit: "c2"},
		},
		State: domain.ArrowStateRunning,
		LastReturn: &domainRuntime.Return{
			Method:  domain.MethodExecute,
			Outcome: outcome,
		},
	}

	result := mappers.ArrowDetailDTOFrom(view)

	require.NotNil(t, result)
	assert.Equal(t, domain.Namespace("github.com/org/repo@v1.0.0"), result.Namespace)
	assert.Equal(t, "Repo", result.Name)
	assert.Equal(t, "desc", result.Description)
	assert.Equal(t, "MIT", result.License)
	assert.Equal(t, []string{"t"}, result.Tags)
	assert.Equal(t, []domain.Variable{{Name: "VAR"}}, result.Variables)
	assert.Equal(t, at, result.InstalledAt)
	assert.Equal(t, lastUsed, result.LastUsedAt)
	assert.True(t, result.UserInstalled)
	assert.True(t, result.Outdated)
	assert.Equal(t, domain.ArrowStateRunning, result.State)
	assert.Nil(t, result.ActiveRun)
	assert.Equal(t, domain.MethodExecute, result.LastReturn.Method)
}

func TestArrowDetailDTOFrom_OriginAndGenerator(t *testing.T) {
	generator := &domain.ArrowGenerator{Name: "generator/1", Confidence: "low", Warnings: []string{"name_mismatch"}}
	testCases := []struct {
		name       string
		generator  *domain.ArrowGenerator
		wantOrigin string
	}{
		{name: "declared", wantOrigin: domain.ArrowOriginDeclared},
		{name: "inferred", generator: generator, wantOrigin: domain.ArrowOriginInferred},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			view := &models.ArrowDetailView{
				Metadata: domain.Arrow{
					Namespace: "github.com/org/repo@v1.0.0",
					ArrowMeta: domain.ArrowMeta{Generator: tc.generator},
				},
			}

			result := mappers.ArrowDetailDTOFrom(view)

			require.NotNil(t, result)
			assert.Equal(t, tc.wantOrigin, result.Origin)
			assert.Equal(t, tc.generator, result.Generator)
		})
	}
}

func TestArrowDetailDTOFrom_NeverUsed_LastUsedAtIsZero(t *testing.T) {
	view := &models.ArrowDetailView{
		Metadata: domain.Arrow{Namespace: "github.com/org/repo@v1.0.0"},
	}

	result := mappers.ArrowDetailDTOFrom(view)

	require.NotNil(t, result)
	assert.True(t, result.LastUsedAt.IsZero())
	assert.False(t, result.Outdated)
}

func TestArrowDetailDTOFrom_CarriesVersioning(t *testing.T) {
	available := &domain.Available{Ref: "v1.1.0", Commit: "c2"}
	view := &models.ArrowDetailView{
		Metadata: domain.Arrow{
			Namespace:    "github.com/org/repo@stable",
			SelectorKind: domain.SelectorChannel,
			Resolved:     domain.Resolved{Ref: "v1.0.0", Commit: "c1", Fingerprint: "f"},
			Available:    available,
		},
	}

	result := mappers.ArrowDetailDTOFrom(view)

	require.NotNil(t, result)
	assert.Equal(t, domain.SelectorChannel, result.SelectorKind)
	assert.Equal(t, domain.Resolved{Ref: "v1.0.0", Commit: "c1", Fingerprint: "f"}, result.Resolved)
	assert.Equal(t, available, result.Available)
	assert.True(t, result.Outdated)
}

func TestArrowDetailDTOFrom_LegacyZeroRow_HasNoVersioning(t *testing.T) {
	result := mappers.ArrowDetailDTOFrom(&models.ArrowDetailView{
		Metadata: domain.Arrow{Namespace: "github.com/org/repo@v1.0.0"},
	})

	require.NotNil(t, result)
	assert.Equal(t, domain.SelectorPin, result.SelectorKind)
	assert.Empty(t, result.Resolved.Ref)
	assert.Nil(t, result.Available)
}

func TestArrowDetailDTOFrom_Stars(
	t *testing.T,
) {
	result := mappers.ArrowDetailDTOFrom(&models.ArrowDetailView{
		Metadata: domain.Arrow{Namespace: "github.com/org/repo@stable", Stars: new(1240)},
	})

	assert.Equal(t, &models.ArrowDetailDTO{
		Namespace: "github.com/org/repo@stable",
		Origin:    domain.ArrowOriginDeclared,
		Stars:     new(1240),
	}, result)
}

func TestArrowDetailDTOFrom_Usage(
	t *testing.T,
) {
	usage := &diskusage.Usage{Bytes: 412345678, Files: 1204}

	result := mappers.ArrowDetailDTOFrom(&models.ArrowDetailView{Metadata: domain.Arrow{Usage: usage}})

	assert.Equal(t, usage, result.Usage)
}
