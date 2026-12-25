package dto_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/tests/contractexample"
)

func TestArrowListItemDTOFrom(t *testing.T) {
	installedAt := time.Date(2026, 4, 11, 15, 33, 0, 0, time.UTC)
	lastUsedAt := time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC)
	a := models.ArrowListDTO{
		Namespace:   domain.Namespace("github.com/user/repo"),
		Name:        "My Arrow",
		Description: "desc",
		Tags:        []string{"tag1"},
		Versions: []models.InstalledVersionDTO{
			{
				Ref:         "v1.0.0",
				State:       domain.ArrowStateReady,
				InstalledAt: installedAt,
				LastUsedAt:  lastUsedAt,
			},
		},
	}
	d := dto.ArrowListItemDTOFrom(a)
	assert.Equal(t, "github.com/user/repo", d.Namespace)
	assert.Equal(t, "My Arrow", d.Name)
	assert.Equal(t, "desc", d.Description)
	assert.Equal(t, []string{"tag1"}, d.Tags)
	require.Len(t, d.Versions, 1)
	assert.Equal(t, "v1.0.0", d.Versions[0].Ref)
	assert.Equal(t, "ready", d.Versions[0].State)
	assert.Equal(t, "2026-04-11T15:33:00Z", d.Versions[0].InstalledAt)
	assert.Equal(t, "2026-08-01T09:30:00Z", d.Versions[0].LastUsedAt)
}

func TestArrowListItemDTOFrom_NeverUsed_LastUsedAtOmitted(t *testing.T) {
	a := models.ArrowListDTO{
		Namespace: domain.Namespace("github.com/user/repo"),
		Versions: []models.InstalledVersionDTO{
			{Ref: "v1.0.0", State: domain.ArrowStateReady},
		},
	}
	d := dto.ArrowListItemDTOFrom(a)
	require.Len(t, d.Versions, 1)
	assert.Empty(t, d.Versions[0].LastUsedAt)

	blob, err := json.Marshal(d.Versions[0])
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(blob, &decoded))
	assert.NotContains(t, decoded, "last_used_at")
}

func TestArrowListItemDTOFrom_MediaMapped(t *testing.T) {
	a := models.ArrowListDTO{
		Namespace: domain.Namespace("github.com/user/repo"),
		Name:      "My Arrow",
		Media:     domain.ArrowMedia{Icon: "https://example.com/icon.png", Banner: "https://example.com/banner.png"},
	}
	d := dto.ArrowListItemDTOFrom(a)
	assert.Equal(t, "https://example.com/icon.png", d.Media.Icon)
	assert.Equal(t, "https://example.com/banner.png", d.Media.Banner)
}

// A version row's ref reaches the client under one name. `version` was a second
// wire name for the same fact and is gone; the row's own ref answers both, so a
// client reading either key must find `ref` and nothing beside it.
func TestInstalledVersionItemDTO_WireShape(t *testing.T) {
	d := dto.ArrowListItemDTOFrom(models.ArrowListDTO{
		Namespace: domain.Namespace("github.com/user/repo"),
		Versions: []models.InstalledVersionDTO{
			{
				Ref:         "v1.0.0",
				State:       domain.ArrowStateReady,
				InstalledAt: time.Date(2026, 4, 11, 15, 33, 0, 0, time.UTC),
			},
		},
	})
	require.Len(t, d.Versions, 1)

	blob, err := json.Marshal(d.Versions[0])
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(blob, &decoded))

	assert.NotContains(t, decoded, "version")
	assert.Equal(t, "v1.0.0", decoded["ref"])
	assert.Equal(t, "ready", decoded["state"])
	assert.Equal(t, "2026-04-11T15:33:00Z", decoded["installed_at"])
}

func TestArrowListItemDTO_WireShape_Version(
	t *testing.T,
) {
	d := dto.ArrowListItemDTOFrom(models.ArrowListDTO{
		Namespace: domain.Namespace("github.com/user/repo"),
		Versions: []models.InstalledVersionDTO{{
			Ref:         "stable",
			ResolvedRef: "v1.4.0",
			State:       domain.ArrowStateReady,
			InstalledAt: time.Date(2026, 4, 11, 15, 33, 0, 0, time.UTC),
			LastUsedAt:  time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC),
			Startable:   true,
		}},
	})

	blob, err := json.Marshal(d.Versions[0])
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(blob, &got))

	assert.Equal(t, map[string]any{
		"ref":          "stable",
		"resolved_ref": "v1.4.0",
		"state":        "ready",
		"installed_at": "2026-04-11T15:33:00Z",
		"last_used_at": "2026-08-01T09:30:00Z",
		"startable":    true,
	}, got)
}

func TestArrowListItemDTO_WireShape_InstalledAt(t *testing.T) {
	testCases := []struct {
		name        string
		installedAt time.Time
		want        any
	}{
		{"never installed omits the stamp", time.Time{}, nil},
		{"installed emits RFC3339", time.Date(2026, 4, 11, 15, 33, 0, 0, time.UTC), "2026-04-11T15:33:00Z"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := dto.ArrowListItemDTOFrom(models.ArrowListDTO{
				Namespace: domain.Namespace("github.com/user/repo"),
				Versions: []models.InstalledVersionDTO{{
					Ref: "v1.0.0", State: domain.ArrowStateAbsent, InstalledAt: tc.installedAt,
				}},
			})

			blob, err := json.Marshal(d.Versions[0])
			require.NoError(t, err)
			var got map[string]any
			require.NoError(t, json.Unmarshal(blob, &got))

			assert.Equal(t, tc.want, got["installed_at"])
			assert.NotContains(t, string(blob), "0001-01-01")
		})
	}
}

func TestArrowListItemDTOFrom_OriginAndConfidence(t *testing.T) {
	testCases := []struct {
		name           string
		in             models.ArrowListDTO
		wantOrigin     string
		wantConfidence string
		wantKey        bool
	}{
		{name: "declared omits confidence", in: models.ArrowListDTO{Origin: "declared"}, wantOrigin: "declared"},
		{name: "inferred carries confidence", in: models.ArrowListDTO{Origin: "inferred", Confidence: "high"}, wantOrigin: "inferred", wantConfidence: "high", wantKey: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := dto.ArrowListItemDTOFrom(tc.in)

			assert.Equal(t, tc.wantOrigin, d.Origin)
			assert.Equal(t, tc.wantConfidence, d.Confidence)
			blob, err := json.Marshal(d)
			require.NoError(t, err)
			var decoded map[string]any
			require.NoError(t, json.Unmarshal(blob, &decoded))
			assert.Equal(t, tc.wantOrigin, decoded["origin"])
			_, hasKey := decoded["confidence"]
			assert.Equal(t, tc.wantKey, hasKey)
		})
	}
}

func TestArrowListItemDTO_Library_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/arrow_list.json", []dto.ArrowListItemDTO{
		{
			Namespace: "github.com/char2cs/crowbar", Name: "Crowbar", Description: "Many coding agents, one window",
			Tags: []string{"developer-tools"}, Media: domain.ArrowMedia{Icon: "https://example.com/crowbar.png", Banner: ""},
			Versions: []dto.InstalledVersionItemDTO{{Ref: "stable", ResolvedRef: "v1.4.0", State: "running", InstalledAt: "2026-12-20T10:00:00Z", LastUsedAt: "2026-12-23T08:00:00Z", Startable: true}},
			Origin:   "declared", CompatibleOS: []string{"darwin/arm64", "linux/amd64"}, Stars: new(1240), Startable: true,
			Accepts: crowbarAccepts(),
		},
		{
			Namespace: "github.com/acme/crowbar-jira", Name: "Jira", Description: "Jira issues beside every chat",
			Tags: []string{"quiver-ext-crowbar"}, Media: domain.ArrowMedia{},
			Versions: []dto.InstalledVersionItemDTO{{Ref: "stable", ResolvedRef: "v0.3.0", State: "ready", InstalledAt: "2026-12-21T09:30:00Z"}},
			Origin:   "declared", CompatibleOS: []string{"darwin/arm64", "linux/amd64"},
			Extends: "github.com/char2cs/crowbar", ExtensionType: "extension", Parent: "github.com/char2cs/crowbar@stable",
		},
		{
			Namespace: "github.com/acme/blender", Name: "Blender", Description: "3D creation suite",
			Tags: []string{"graphics"}, Media: domain.ArrowMedia{},
			Versions: []dto.InstalledVersionItemDTO{{Ref: "stable", State: "absent", Startable: true}},
			Origin:   "inferred", Confidence: "medium", HostConfidence: "high",
			CompatibleOS: []string{"darwin/arm64", "windows/arm64"}, Stars: new(0), Startable: true,
		},
	})
}

func TestArrowListItemDTOFrom_PlatformsStarsHostConfidenceAndStartable(
	t *testing.T,
) {
	testCases := []struct {
		name string
		in   models.ArrowListDTO
		want dto.ArrowListItemDTO
	}{
		{
			name: "known",
			in: models.ArrowListDTO{
				CompatibleOS:   []domain.OS{domain.OSDarwinARM64, domain.OSLinuxAMD64},
				Stars:          new(1240),
				HostConfidence: "high",
				Startable:      true,
				Parent:         "github.com/char2cs/crowbar@stable",
			},
			want: dto.ArrowListItemDTO{
				Versions:       []dto.InstalledVersionItemDTO{},
				CompatibleOS:   []string{"darwin/arm64", "linux/amd64"},
				Stars:          new(1240),
				HostConfidence: "high",
				Startable:      true,
				Parent:         "github.com/char2cs/crowbar@stable",
			},
		},
		{
			name: "unknown",
			want: dto.ArrowListItemDTO{
				Versions:     []dto.InstalledVersionItemDTO{},
				CompatibleOS: []string{},
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, dto.ArrowListItemDTOFrom(tc.in))
		})
	}
}
