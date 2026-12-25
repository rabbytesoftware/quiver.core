package mappers_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/mappers"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/assessment"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestArrowListDTOsFrom_Empty(
	t *testing.T,
) {
	result := mappers.ArrowListDTOsFrom(nil, domain.OSLinuxAMD64)
	assert.Empty(t, result)
}

func TestArrowListDTOsFrom_MediaMapped(
	t *testing.T,
) {
	views := []models.ArrowView{
		{
			Namespace: "github.com/org/repo",
			Metadata: domain.Arrow{
				ArrowMeta: domain.ArrowMeta{
					Name:  "Repo",
					Media: domain.ArrowMedia{Icon: "https://example.com/icon.png", Banner: "https://example.com/banner.png"},
				},
			},
		},
	}
	result := mappers.ArrowListDTOsFrom(views, domain.OSLinuxAMD64)
	assert.Len(t, result, 1)
	assert.Equal(t, "https://example.com/icon.png", result[0].Media.Icon)
	assert.Equal(t, "https://example.com/banner.png", result[0].Media.Banner)
}

func TestArrowListDTOsFrom_MapsVersions(
	t *testing.T,
) {
	at := time.Now().UTC()
	lastUsed := at.Add(time.Hour)
	views := []models.ArrowView{
		{
			Namespace: "github.com/org/repo",
			Metadata: domain.Arrow{
				ArrowMeta: domain.ArrowMeta{Name: "Repo", Description: "desc", Tags: []string{"tag1"}},
			},
			Versions: []models.VersionView{
				{
					Namespace: "github.com/org/repo@v1.0.0",
					State:     domain.ArrowStateReady,
					Metadata: domain.Arrow{
						InstalledAt: at,
						LastUsedAt:  lastUsed,
					},
				},
			},
		},
	}

	result := mappers.ArrowListDTOsFrom(views, domain.OSLinuxAMD64)

	assert.Len(t, result, 1)
	dto := result[0]
	assert.Equal(t, domain.Namespace("github.com/org/repo"), dto.Namespace)
	assert.Equal(t, "Repo", dto.Name)
	assert.Equal(t, "desc", dto.Description)
	assert.Equal(t, []string{"tag1"}, dto.Tags)
	assert.Len(t, dto.Versions, 1)
	ver := dto.Versions[0]
	assert.Equal(t, "v1.0.0", ver.Ref)
	assert.Equal(t, domain.ArrowStateReady, ver.State)
	assert.Equal(t, at, ver.InstalledAt)
	assert.Equal(t, lastUsed, ver.LastUsedAt)
}

func TestArrowListDTOsFrom_UninstalledVersionStillNamesItsRef(
	t *testing.T,
) {
	views := []models.ArrowView{
		{
			Namespace: "github.com/org/repo",
			Versions: []models.VersionView{
				{
					Namespace: "github.com/org/repo@v2.0.0",
					State:     domain.ArrowStateAbsent,
					Metadata:  domain.Arrow{},
				},
			},
		},
	}

	result := mappers.ArrowListDTOsFrom(views, domain.OSLinuxAMD64)

	assert.Len(t, result, 1)
	assert.Len(t, result[0].Versions, 1)
	ver := result[0].Versions[0]
	assert.Equal(t, "v2.0.0", ver.Ref)
	assert.Equal(t, domain.ArrowStateAbsent, ver.State)
	assert.True(t, ver.InstalledAt.IsZero())
	assert.True(t, ver.LastUsedAt.IsZero())
}

func TestArrowListDTOsFrom_VersionCarriesResolvedRef(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		metadata domain.Arrow
		want     string
	}{
		{"resolved", domain.Arrow{Resolved: domain.Resolved{Ref: "v1.4.0", Commit: "c"}}, "v1.4.0"},
		{"legacy row", domain.Arrow{}, ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := mappers.ArrowListDTOsFrom([]models.ArrowView{{
				Namespace: "github.com/org/repo",
				Versions: []models.VersionView{{
					Namespace: "github.com/org/repo@stable",
					Metadata:  tc.metadata,
				}},
			}}, domain.OSLinuxAMD64)

			assert.Len(t, result[0].Versions, 1)
			assert.Equal(t, "stable", result[0].Versions[0].Ref)
			assert.Equal(t, tc.want, result[0].Versions[0].ResolvedRef)
		})
	}
}

func TestArrowListDTOsFrom_OriginAndConfidence(
	t *testing.T,
) {
	testCases := []struct {
		name           string
		generator      *domain.ArrowGenerator
		wantOrigin     string
		wantConfidence string
	}{
		{name: "declared", generator: nil, wantOrigin: domain.ArrowOriginDeclared},
		{name: "inferred", generator: &domain.ArrowGenerator{Name: "generator/1", Confidence: "medium"}, wantOrigin: domain.ArrowOriginInferred, wantConfidence: "medium"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			views := []models.ArrowView{{
				Namespace: "github.com/org/repo",
				Metadata:  domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: "Repo", Generator: tc.generator}},
			}}

			result := mappers.ArrowListDTOsFrom(views, domain.OSLinuxAMD64)

			assert.Len(t, result, 1)
			assert.Equal(t, tc.wantOrigin, result[0].Origin)
			assert.Equal(t, tc.wantConfidence, result[0].Confidence)
		})
	}
}

func TestArrowListDTOsFrom_PlatformsAndStars(
	t *testing.T,
) {
	result := mappers.ArrowListDTOsFrom([]models.ArrowView{{
		Namespace: "github.com/org/repo",
		Metadata: domain.Arrow{
			Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}, domain.OSDarwinARM64: {}},
			Stars:   new(1240),
		},
	}}, domain.OSLinuxAMD64)

	assert.Equal(t, []models.ArrowListDTO{{
		Namespace:    "github.com/org/repo",
		Versions:     []models.InstalledVersionDTO{},
		Origin:       domain.ArrowOriginDeclared,
		CompatibleOS: []domain.OS{domain.OSDarwinARM64, domain.OSLinuxAMD64},
		Stars:        new(1240),
	}}, result)
}

func TestArrowListDTOsFrom_HostConfidence(
	t *testing.T,
) {
	views := []models.ArrowView{{Metadata: domain.Arrow{ArrowMeta: domain.ArrowMeta{Generator: &domain.ArrowGenerator{
		Name:       "fletcher/1",
		Confidence: "medium",
		Platforms:  map[domain.OS]assessment.Assessment{domain.OSLinuxAMD64: {Confidence: "high"}},
	}}}}}

	onLinux := mappers.ArrowListDTOsFrom(views, domain.OSLinuxAMD64)
	onWindows := mappers.ArrowListDTOsFrom(views, domain.OSWindowsAMD64)

	assert.Equal(t, "high", onLinux[0].HostConfidence)
	assert.Empty(t, onWindows[0].HostConfidence)
}

func TestArrowListDTOsFrom_Startable(
	t *testing.T,
) {
	start := step.StepList{step.NewRunStep("Start", "true", false, "", true)}
	views := []models.ArrowView{{Metadata: domain.Arrow{Targets: map[domain.OS]domain.Target{
		domain.OSLinuxAMD64: {Lifecycle: domain.TargetLifecycle{Execute: start}},
		domain.OSLinuxARM64: {},
	}}}}

	onLinux := mappers.ArrowListDTOsFrom(views, domain.OSLinuxAMD64)
	onLinuxARM := mappers.ArrowListDTOsFrom(views, domain.OSLinuxARM64)
	onWindows := mappers.ArrowListDTOsFrom(views, domain.OSWindowsAMD64)

	assert.True(t, onLinux[0].Startable)
	assert.False(t, onLinuxARM[0].Startable)
	assert.False(t, onWindows[0].Startable)
}

func TestArrowListDTOsFrom_StartableOfEachVersion(
	t *testing.T,
) {
	start := step.StepList{step.NewRunStep("Start", "true", false, "", true)}
	stable := domain.Arrow{Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {}}}
	nightly := domain.Arrow{Targets: map[domain.OS]domain.Target{
		domain.OSLinuxAMD64: {Lifecycle: domain.TargetLifecycle{Execute: start}},
	}}

	result := mappers.ArrowListDTOsFrom([]models.ArrowView{{
		Metadata: stable,
		Versions: []models.VersionView{
			{Namespace: "github.com/org/repo@stable", Metadata: stable},
			{Namespace: "github.com/org/repo@nightly", Metadata: nightly},
		},
	}}, domain.OSLinuxAMD64)

	assert.False(t, result[0].Startable)
	assert.Equal(t, []models.InstalledVersionDTO{
		{Ref: "stable"},
		{Ref: "nightly", Startable: true},
	}, result[0].Versions)
}

func TestArrowDTOs_SayWhatAnArrowExtendsAndAccepts(
	t *testing.T,
) {
	types := []domain.ExtensionType{{Key: "theme", Label: "Theme", Plural: "Themes"}}
	testCases := []struct {
		name  string
		arrow domain.Arrow
		want  models.Extension
	}{
		{name: "a whole arrow"},
		{name: "a parent", arrow: domain.Arrow{Extensions: types}, want: models.Extension{Accepts: types}},
		{
			name:  "an extension",
			arrow: domain.Arrow{Extends: &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"}},
			want:  models.Extension{Extends: "github.com/char2cs/crowbar", ExtensionType: "theme"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			listed := mappers.ArrowListDTOsFrom([]models.ArrowView{{Metadata: tc.arrow}}, domain.OSLinuxAMD64)
			detail := mappers.ArrowDetailDTOFrom(&models.ArrowDetailView{Metadata: tc.arrow})

			assert.Equal(t, tc.want, listed[0].Extension)
			assert.Equal(t, tc.want, detail.Extension)
		})
	}
}
