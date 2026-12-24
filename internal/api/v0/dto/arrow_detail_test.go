package dto_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/disk"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/extension"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/method"
	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/platform"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestArrowDetailDTOFrom(t *testing.T) {
	a := &models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo"),
		Name:      "My Arrow",
		Tags:      []string{"tag1"},
		State:     domain.ArrowStateReady,
	}
	d := dto.ArrowDetailDTOFrom(a)
	assert.Equal(t, "github.com/user/repo", d.Namespace)
	assert.Equal(t, "My Arrow", d.Name)
	assert.Equal(t, "ready", d.State)
	assert.Nil(t, d.ActiveRun)
}

func TestArrowDetailDTOFrom_WithActiveRunAndReturn(t *testing.T) {
	a := &models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo"),
		ActiveRun: &domainRuntime.Execution{
			Method:    "run",
			Variables: map[string]string{"KEY": "val"},
		},
		LastReturn: &domainRuntime.Return{
			Method:  "run",
			Outcome: domainRuntime.ExecutionOutcomeSuccess,
		},
	}
	d := dto.ArrowDetailDTOFrom(a)
	require.NotNil(t, d.ActiveRun)
	assert.Equal(t, "run", d.ActiveRun.Method)
	require.NotNil(t, d.LastReturn)
	assert.Equal(t, "success", d.LastReturn.Outcome)
}

func TestArrowDetailDTOFrom_WithInstalledAt(t *testing.T) {
	installedTime := time.Date(2026, 4, 21, 12, 30, 45, 0, time.UTC)
	a := &models.ArrowDetailDTO{
		Namespace:   domain.Namespace("github.com/user/repo@v1.2.3"),
		InstalledAt: installedTime,
	}
	d := dto.ArrowDetailDTOFrom(a)
	assert.Equal(t, "github.com/user/repo@v1.2.3", d.Namespace)
	assert.Equal(t, "2026-04-21T12:30:45Z", d.InstalledAt)
}

func TestArrowDetailDTOFrom_WithLastUsedAt(t *testing.T) {
	lastUsedTime := time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC)
	a := &models.ArrowDetailDTO{
		Namespace:  domain.Namespace("github.com/user/repo@v1.2.3"),
		LastUsedAt: lastUsedTime,
	}
	d := dto.ArrowDetailDTOFrom(a)
	assert.Equal(t, "2026-08-01T09:30:00Z", d.LastUsedAt)
}

// Which ref an arrow is installed at is the ref its namespace names, so the
// detail response carries no `installed_ref` restating it. What the response
// does have to say is whether that ref is on disk, and `installed_at` is dropped
// entirely rather than sent as a zero time when it is not.
func TestArrowDetailDTO_WireShape_UninstalledOmitsTheStamp(t *testing.T) {
	installed, err := json.Marshal(dto.ArrowDetailDTOFrom(&models.ArrowDetailDTO{
		Namespace:   domain.Namespace("github.com/user/repo@v1.2.3"),
		InstalledAt: time.Date(2026, 4, 21, 12, 30, 45, 0, time.UTC),
	}))
	require.NoError(t, err)

	uninstalled, err := json.Marshal(dto.ArrowDetailDTOFrom(&models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo@v1.2.3"),
	}))
	require.NoError(t, err)

	var withStamp, without map[string]any
	require.NoError(t, json.Unmarshal(installed, &withStamp))
	require.NoError(t, json.Unmarshal(uninstalled, &without))

	assert.NotContains(t, withStamp, "installed_ref")
	assert.NotContains(t, without, "installed_ref")
	assert.Equal(t, "2026-04-21T12:30:45Z", withStamp["installed_at"])
	assert.NotContains(t, without, "installed_at")
	assert.Equal(t, "github.com/user/repo@v1.2.3", without["namespace"])
}

func TestArrowDetailDTOFrom_Origin(t *testing.T) {
	generator := &domain.ArrowGenerator{Name: "generator/1", Confidence: "medium"}
	testCases := []struct {
		name          string
		origin        string
		generator     *domain.ArrowGenerator
		wantInference *dto.InferenceDTO
	}{
		{name: "declared", origin: domain.ArrowOriginDeclared},
		{
			name:          "inferred",
			origin:        domain.ArrowOriginInferred,
			generator:     generator,
			wantInference: dto.InferenceDTOFrom(generator),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			d := dto.ArrowDetailDTOFrom(&models.ArrowDetailDTO{
				Namespace: domain.Namespace("github.com/user/repo"),
				Origin:    tc.origin,
				Generator: tc.generator,
			})
			assert.Equal(t, tc.origin, d.Origin)
			assert.Equal(t, tc.wantInference, d.Inference)
		})
	}
}

func TestArrowDetailDTOFrom_WithOutdated(t *testing.T) {
	a := &models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo@develop"),
		Outdated:  true,
	}
	d := dto.ArrowDetailDTOFrom(a)
	assert.True(t, d.Outdated)
}

func TestArrowDetailDTO_WireShape_NotOutdated(t *testing.T) {
	notOutdated, err := json.Marshal(dto.ArrowDetailDTOFrom(&models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo@v1.2.3"),
	}))
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(notOutdated, &got))

	assert.Equal(t, false, got["outdated"])
}

// An arrow that has never been executed must not report a last_used_at at
// all, rather than a zero time.
func TestArrowDetailDTO_WireShape_NeverUsedOmitsTheStamp(t *testing.T) {
	neverUsed, err := json.Marshal(dto.ArrowDetailDTOFrom(&models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo@v1.2.3"),
	}))
	require.NoError(t, err)

	var without map[string]any
	require.NoError(t, json.Unmarshal(neverUsed, &without))

	assert.NotContains(t, without, "last_used_at")
}

func detailWire(t *testing.T, a *models.ArrowDetailDTO) map[string]any {
	t.Helper()

	blob, err := json.Marshal(dto.ArrowDetailDTOFrom(a))
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(blob, &got))
	return got
}

// A row written before selectors existed carries no kind; it is a pin, and the
// wire must say so rather than send an empty string.
func TestArrowDetailDTO_WireShape_LegacyZeroRow(t *testing.T) {
	got := detailWire(t, &models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo@v1.2.3"),
	})

	assert.Equal(t, "pin", got["selector_kind"])
	assert.Equal(t, "", got["resolved_ref"])
	assert.Equal(t, "", got["installed_commit"])
	assert.NotContains(t, got, "available")
	assert.Equal(t, false, got["outdated"])
}

func TestArrowDetailDTO_WireShape_Available(t *testing.T) {
	got := detailWire(t, &models.ArrowDetailDTO{
		Namespace:    domain.Namespace("github.com/user/repo@stable"),
		SelectorKind: domain.SelectorChannel,
		Resolved:     domain.Resolved{Ref: "v1.0.0", Commit: "c1", Fingerprint: "fp"},
		Available:    &domain.Available{Ref: "v1.1.0", Commit: "c2"},
		Outdated:     true,
	})

	assert.Equal(t, "channel", got["selector_kind"])
	assert.Equal(t, "v1.0.0", got["resolved_ref"])
	assert.Equal(t, "c1", got["installed_commit"])
	assert.Equal(t, map[string]any{"ref": "v1.1.0", "commit": "c2"}, got["available"])
	assert.Equal(t, true, got["outdated"])
}

func TestArrowDetailDTO_WireShape_SelectorKindNames(t *testing.T) {
	testCases := []struct {
		name string
		kind domain.SelectorKind
		want string
	}{
		{"pin", domain.SelectorPin, "pin"},
		{"channel", domain.SelectorChannel, "channel"},
		{"constraint", domain.SelectorConstraint, "constraint"},
		{"commit", domain.SelectorCommit, "commit"},
		{"tag pin", domain.SelectorTagPin, "pin"},
		{"branch pin", domain.SelectorBranchPin, "pin"},
		{"ordered channel", domain.SelectorOrderedChannel, "channel"},
		{"pointer channel", domain.SelectorPointerChannel, "channel"},
		{"branch channel", domain.SelectorBranchChannel, "channel"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := detailWire(t, &models.ArrowDetailDTO{SelectorKind: tc.kind})
			assert.Equal(t, tc.want, got["selector_kind"])
		})
	}
}

// Quiver's own versioning bookkeeping from before the selector model must not
// reappear on the wire.
func TestArrowDetailDTO_WireShape_NoRemovedFields(t *testing.T) {
	got := detailWire(t, &models.ArrowDetailDTO{
		SelectorKind: domain.SelectorConstraint,
		Resolved:     domain.Resolved{Ref: "v1.0.0", Commit: "c1", Fingerprint: "fp"},
		Available:    &domain.Available{Ref: "v1.1.0", Commit: "c2"},
	})

	for _, key := range []string{
		"installed_ref", "channel", "installed_constraint", "recommended_ref",
		"pinned_ref", "ref_is_branch", "ref_commit_sha", "resolved", "fingerprint",
	} {
		assert.NotContains(t, got, key)
	}
}

func TestArrowDetailDTO_WireShape_License(t *testing.T) {
	got := detailWire(t, &models.ArrowDetailDTO{
		Namespace: domain.Namespace("github.com/user/repo@v1.2.3"),
		License:   "MIT",
	})

	assert.Equal(t, "MIT", got["license"])
}

func TestArrowDetailDTO_InstalledArrow_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/arrow_detail.json", dto.ArrowDetailDTO{
		Namespace: "github.com/acme/game@stable", Name: "Game", Description: "A small multiplayer game", License: "MIT",
		State: "ready", Tags: []string{"game"}, InstalledAt: "2026-12-20T10:00:00Z", LastUsedAt: "2026-12-22T21:15:00Z",
		UserInstalled: true, SelectorKind: "channel", ResolvedRef: "v1.4.0", InstalledCommit: "4f0c2a9",
		Available: &dto.AvailableDTO{Ref: "v1.5.0", Commit: "b81d37e"}, Outdated: true,
		Origin: "inferred",
		Inference: &dto.InferenceDTO{
			Generator: "fletcher/1", Confidence: "medium", Warnings: []string{"emulated"},
			Platforms: map[string]platform.InferenceDTO{
				"darwin/arm64":  {Confidence: "high", Warnings: []string{}},
				"windows/arm64": {Confidence: "medium", Warnings: []string{"emulated"}},
			},
		},
		Stars: new(1240), Methods: gameMethods(),
		Usage: &disk.UsageDTO{
			Bytes: 412345678, Files: 1204, MeasuredAt: time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC),
		},
	})
}

func TestArrowDetailDTO_Parent_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/arrow_detail_parent.json", dto.ArrowDetailDTO{
		Namespace: "github.com/char2cs/crowbar@stable", Name: "Crowbar", Description: "Many coding agents, one window", License: "MIT",
		State: "absent", Tags: []string{"developer-tools"}, UserInstalled: false, SelectorKind: "channel", Origin: "declared",
		Accepts: crowbarAccepts(),
		Methods: []method.DTO{},
	})
}

func TestArrowDetailDTO_Extension_MatchesContract(
	t *testing.T,
) {
	contractexample.ContractExample(t, "testdata/contract/arrow_detail_extension.json", dto.ArrowDetailDTO{
		Namespace: "github.com/acme/crowbar-jira@stable", Name: "Jira", Description: "Jira issues beside every chat", License: "MIT",
		State: "ready", Tags: []string{"quiver-ext-crowbar"}, InstalledAt: "2026-12-21T09:30:00Z", UserInstalled: true,
		SelectorKind: "channel", ResolvedRef: "v0.3.0", InstalledCommit: "91ce55d", Origin: "declared",
		Extends: "github.com/char2cs/crowbar", ExtensionType: "extension", Parent: "github.com/char2cs/crowbar@stable",
		Methods: []method.DTO{
			{Name: "install", Kind: "lifecycle", Consent: method.ConsentDTO{Required: false, Permissions: []method.ConsentPermissionDTO{}}},
			{Name: "uninstall", Kind: "lifecycle", Consent: method.ConsentDTO{Required: false, Permissions: []method.ConsentPermissionDTO{}}},
		},
	})
}

func gameMethods() []method.DTO {
	return []method.DTO{
		{Name: "install", Kind: "lifecycle", Consent: method.ConsentDTO{Required: false, Permissions: []method.ConsentPermissionDTO{}}},
		{Name: "execute", Kind: "lifecycle", Consent: method.ConsentDTO{Required: true, Permissions: []method.ConsentPermissionDTO{
			{Type: "internet", Arrow: "github.com/acme/game@stable", Ports: []string{"GAME_PORT"}},
		}}},
		{Name: "backup", Kind: "custom", AvailableIn: []string{"running"}, Consent: method.ConsentDTO{Required: false, Permissions: []method.ConsentPermissionDTO{}}},
	}
}

func crowbarAccepts() []extension.AcceptedTypeDTO {
	return []extension.AcceptedTypeDTO{
		{Key: "extension", Label: "Extension", Plural: "Extensions"},
		{Key: "theme", Label: "Theme", Plural: "Themes"},
	}
}

func TestArrowDetailDTOFrom_Stars(
	t *testing.T,
) {
	known := detailWire(t, &models.ArrowDetailDTO{Stars: new(1240)})
	unknown := detailWire(t, &models.ArrowDetailDTO{})

	assert.InDelta(t, 1240, known["stars"], 0)
	assert.NotContains(t, unknown, "stars")
}

func TestArrowDetailDTOFrom_Usage(
	t *testing.T,
) {
	measured := detailWire(t, &models.ArrowDetailDTO{Usage: &diskusage.Usage{
		Bytes: 412345678, Files: 1204, MeasuredAt: time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC),
	}})
	never := detailWire(t, &models.ArrowDetailDTO{})

	assert.Equal(t, map[string]any{
		"bytes": float64(412345678), "files": float64(1204), "measured_at": "2026-12-23T14:05:00Z",
	}, measured["usage"])
	assert.NotContains(t, never, "usage")
}

func TestArrowDetailDTOFrom_Parent(
	t *testing.T,
) {
	got := dto.ArrowDetailDTOFrom(&models.ArrowDetailDTO{Parent: "github.com/char2cs/crowbar@stable"})

	assert.Equal(t, "github.com/char2cs/crowbar@stable", got.Parent)
}
