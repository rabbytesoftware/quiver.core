package dto_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
)

func TestInferenceDTOFrom_Nil(t *testing.T) {
	assert.Nil(t, dto.InferenceDTOFrom(nil))
}

func TestInferenceDTOFrom_MadeBeforeTheSplit_KeepsTheOneList(
	t *testing.T,
) {
	raw, err := json.Marshal(dto.InferenceDTOFrom(&domain.ArrowGenerator{
		Name:       "generator/1",
		Confidence: "low",
		Warnings:   []string{"name_mismatch", "emulated"},
	}))

	require.NoError(t, err)
	assert.JSONEq(t, `{"generator":"generator/1","confidence":"low","warnings":["name_mismatch","emulated"]}`, string(raw))
}

func TestInferenceDTOFrom_Platforms_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/inference.json", *dto.InferenceDTOFrom(&domain.ArrowGenerator{
		Name:       "fletcher/1",
		Confidence: "medium",
		Warnings:   []string{"emulated"},
		Platforms: map[domain.OS]assessment.Assessment{
			domain.OSDarwinARM64:  {Confidence: "high"},
			domain.OSWindowsARM64: {Confidence: "medium", Warnings: []string{"emulated"}},
		},
	}))
}

func TestInferenceDTOFrom_GeneralWarnings_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/inference_general_warnings.json", *dto.InferenceDTOFrom(&domain.ArrowGenerator{
		Name:            "fletcher/1",
		Confidence:      "medium",
		Warnings:        []string{"unpinned_rolling_tag"},
		Platforms:       map[domain.OS]assessment.Assessment{domain.OSDarwinARM64: {Confidence: "medium"}},
		GeneralWarnings: []string{"unpinned_rolling_tag"},
	}))
}
