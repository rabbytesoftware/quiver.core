package dto_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/platform"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestInferenceDTOFrom_Nil(t *testing.T) {
	assert.Nil(t, dto.InferenceDTOFrom(nil))
}

func TestInferenceDTOFrom_MapsAllFields(t *testing.T) {
	got := dto.InferenceDTOFrom(&domain.ArrowGenerator{
		Name:       "generator/1",
		Confidence: "low",
		Warnings:   []string{"name_mismatch", "emulated"},
	})

	require.NotNil(t, got)
	assert.Equal(t, "generator/1", got.Generator)
	assert.Equal(t, "low", got.Confidence)
	assert.Equal(t, []string{"name_mismatch", "emulated"}, got.Warnings)
}

func TestInferenceDTO_Platforms_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/inference.json", dto.InferenceDTO{
		Generator: "fletcher/1", Confidence: "medium", Warnings: []string{"emulated"},
		Platforms: map[string]platform.InferenceDTO{
			"darwin/arm64":  {Confidence: "high", Warnings: []string{}},
			"windows/arm64": {Confidence: "medium", Warnings: []string{"emulated"}},
		},
	})
}

func TestInferenceDTO_GeneralWarnings_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/inference_general_warnings.json", dto.InferenceDTO{
		Generator: "fletcher/1", Confidence: "medium", Warnings: []string{"unpinned_rolling_tag"},
		Platforms: map[string]platform.InferenceDTO{
			"darwin/arm64": {Confidence: "medium", Warnings: []string{}},
		},
		GeneralWarnings: []string{"unpinned_rolling_tag"},
	})
}
