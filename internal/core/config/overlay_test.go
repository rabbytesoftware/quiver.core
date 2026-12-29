package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfiguredAt_MissingFile_ReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	data, corrected, err := ConfiguredAt(path)

	require.NoError(t, err)
	assert.Empty(t, corrected)
	assert.Equal(t, Defaults(), data)
}

func TestConfiguredAt_MalformedYAML_ReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("config:\n  netbridge: [oops\n"), 0o600))

	_, _, err := ConfiguredAt(path)

	require.Error(t, err)
}

func TestConfiguredAt_InvalidField_SanitizesAndReports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("config:\n  vault:\n    ttl: banana\n"), 0o600))

	data, corrected, err := ConfiguredAt(path)

	require.NoError(t, err)
	require.Len(t, corrected, 1)
	assert.Equal(t, "vault.ttl", corrected[0].Key)
	assert.Equal(t, Defaults().Vault.TTL, data.Vault.TTL)
}

func TestSaveAt_RoundTripsNonDefaultFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	want := Defaults()
	want.Netbridge.EphemeralPortStart = 50000
	want.Logger.Level = "debug"

	require.NoError(t, SaveAt(path, want))

	got, corrected, err := ConfiguredAt(path)
	require.NoError(t, err)
	assert.Empty(t, corrected)
	assert.Equal(t, want, got)
}

func TestSaveAt_WritesOnlyNonDefaultLeaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	data := Defaults()
	data.Logger.Level = "debug"

	require.NoError(t, SaveAt(path, data))

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	content := string(raw)
	assert.Contains(t, content, "logger:")
	assert.Contains(t, content, "level: debug")
	assert.NotContains(t, content, "netbridge:")
	assert.NotContains(t, content, "vault:")
	assert.NotContains(t, content, "search:")
}

func TestSaveAt_AllDefaults_WritesNoLeaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	require.NoError(t, SaveAt(path, Defaults()))

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	assert.NotContains(t, string(raw), "level:")
	assert.NotContains(t, string(raw), "netbridge:")

	got, _, err := ConfiguredAt(path)
	require.NoError(t, err)
	assert.Equal(t, Defaults(), got)
}

func TestSaveAt_BooleanFalseIsPersisted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	data := Defaults()
	data.Netbridge.Enabled = false

	require.NoError(t, SaveAt(path, data))

	got, _, err := ConfiguredAt(path)
	require.NoError(t, err)
	assert.False(t, got.Netbridge.Enabled)
}

func TestSaveAt_LeavesNoTempFileBehind(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := Defaults()
	data.Logger.Level = "debug"
	require.NoError(t, SaveAt(path, data))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "config.yaml", entries[0].Name())
}

func TestSaveAt_OverwritesPreviousOverlay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	first := Defaults()
	first.Logger.Level = "debug"
	require.NoError(t, SaveAt(path, first))

	second := Defaults()
	second.Vault.TTL = "48h"
	require.NoError(t, SaveAt(path, second))

	got, _, err := ConfiguredAt(path)
	require.NoError(t, err)
	assert.Equal(t, Defaults().Logger.Level, got.Logger.Level)
	assert.Equal(t, "48h", got.Vault.TTL)
}

func TestSaveAt_EveryFieldRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	want := ConfigData{
		Netbridge: Netbridge{Enabled: false, EphemeralPortStart: 50000, EphemeralPortEnd: 50500, Lease: "2h"},
		API:       API{Host: "tcp://127.0.0.1:9000"},
		Logger:    Logger{Enabled: false, Level: "debug"},
		Manifold: Manifold{
			FetchTimeout: "45s",
			Fletcher:     ManifoldFletcher{Enabled: false},
		},
		Vault: Vault{SweepInterval: "10m", TTL: "48h", IndexTTL: "360h"},
		Arrows: Arrows{
			VersionCheckTTL:      "2h",
			VersionCheckInterval: "3h",
			StarTTL:              "12h",
			ExtractMaxBytes:      1073741824,
		},
		Search: Search{
			PerProviderLimit: 10,
			FetchConcurrency: 4,
			ProviderTimeout:  "20s",
			Unmarked:         SearchUnmarked{MinStars: 5, ProbeLimit: 3},
		},
		Auth: Auth{PairingCodeTTL: "5m", RedeemRateLimit: 5, RedeemRateWindow: "1m"},
		Recommendation: Recommendation{
			Enabled:         false,
			RefreshInterval: "12h",
			CandidateBudget: 10,
			MinEntries:      2,
			Shelves:         Defaults().Recommendation.Shelves,
		},
	}

	require.NoError(t, SaveAt(path, want))

	got, corrected, err := ConfiguredAt(path)
	require.NoError(t, err)
	assert.Empty(t, corrected)
	assert.Equal(t, want, got)
}

func TestSaveAt_CustomShelvesSurviveAnUnrelatedSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := Defaults()
	data.Recommendation.Shelves = []RecommendationShelf{{
		ID:    "mine",
		Title: "Mine",
		Limit: 5,
		Sources: []RecommendationSource{
			{Host: "github", Sort: "stars", MinStars: 10, MaxStars: 50, PushedWithin: "7d"},
		},
	}}
	require.NoError(t, SaveAt(path, data))

	loaded, _, err := ConfiguredAt(path)
	require.NoError(t, err)
	loaded.Logger.Level = "debug"
	require.NoError(t, SaveAt(path, loaded))

	got, _, err := ConfiguredAt(path)
	require.NoError(t, err)
	assert.Equal(t, data.Recommendation.Shelves, got.Recommendation.Shelves)
	assert.Equal(t, "debug", got.Logger.Level)
}

func TestSaveAt_DefaultShelves_AreNotWritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")

	require.NoError(t, SaveAt(path, Defaults()))

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(content), "shelves")
}

func TestSaveAt_UnwritablePath_ReturnsError(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("not a directory"), 0o600))

	err := SaveAt(filepath.Join(blocker, "config.yaml"), Defaults())

	require.Error(t, err)
	content, readErr := os.ReadFile(blocker)
	require.NoError(t, readErr)
	assert.Equal(t, "not a directory", string(content))
}

// Configured resolves the real config path, which is not redirectable on every
// platform, so this only reads. The write path is covered by SaveAt against a
// temp directory above.
func TestConfigured_ReadsRealConfigPathWithoutWriting(t *testing.T) {
	got, _, err := Configured()

	require.NoError(t, err)
	assert.NotEmpty(t, got.API.Host)
	assert.Empty(t, Validate(got))
}

// Guards the overlay against a field that exists in the table but was never
// added to the overlay structs: it would validate and patch correctly, then
// silently fail to persist. Each field is written alone so a missing entry
// cannot be masked by its neighbours.
func TestSaveAt_EveryTableFieldPersists(t *testing.T) {
	for _, key := range Keys() {
		t.Run(key, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")

			data := Defaults()
			RestoreField(&data, changedConfig(), key)
			require.Contains(t, Differing(data, Defaults()), key, "fixture does not change this field")

			require.NoError(t, SaveAt(path, data))

			got, corrected, err := ConfiguredAt(path)
			require.NoError(t, err)
			assert.Empty(t, corrected)
			assert.NotContains(t, Differing(got, data), key, "%s did not survive the round trip", key)
		})
	}
}

func TestConfiguredAt_ASettingThatIsGone_IsPassedOver(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	written := "config:\n  arrows:\n    auto_retry:\n      enabled: true\n      retries: 5\n    version_check_ttl: 2h\n"
	require.NoError(t, os.WriteFile(path, []byte(written), 0o600))
	want := Defaults()
	want.Arrows.VersionCheckTTL = "2h"

	got, corrected, err := configuredAt(path)

	require.NoError(t, err)
	assert.Empty(t, corrected)
	assert.Equal(t, want, got)
}

func TestConfiguredAt_Fletcher_IsOnUnlessThePersonSaysNo(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		written string
		want    bool
	}{
		{name: "nothing written", written: "", want: true},
		{name: "another setting of the manifold", written: "config:\n  manifold:\n    fetch_timeout: 10s\n", want: true},
		{name: "written as on", written: "config:\n  manifold:\n    fletcher:\n      enabled: true\n", want: true},
		{name: "written as off", written: "config:\n  manifold:\n    fletcher:\n      enabled: false\n", want: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			require.NoError(t, os.WriteFile(path, []byte(tc.written), 0o600))

			read, corrected, err := ConfiguredAt(path)
			require.NoError(t, err)
			require.NoError(t, SaveAt(path, read))
			readAgain, _, err := ConfiguredAt(path)

			require.NoError(t, err)
			assert.Empty(t, corrected)
			assert.Equal(t, tc.want, read.Manifold.Fletcher.Enabled)
			assert.Equal(t, read, readAgain)
		})
	}
}
