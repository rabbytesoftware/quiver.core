package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func changedConfig() ConfigData {
	return ConfigData{
		Netbridge: Netbridge{Enabled: false, EphemeralPortStart: 50000, EphemeralPortEnd: 60000, Lease: "1s"},
		API:       API{Host: "tcp://127.0.0.1:1"},
		Logger:    Logger{Enabled: false, Level: "debug"},
		Manifold: Manifold{
			FetchTimeout: "1s",
			Fletcher:     ManifoldFletcher{Enabled: true},
		},
		Vault: Vault{SweepInterval: "1s", TTL: "1s", IndexTTL: "1s"},
		Arrows: Arrows{
			AutoRetry:            ArrowAutoRetry{Enabled: false, Retries: 99},
			VersionCheckTTL:      "1s",
			VersionCheckInterval: "1s",
			AppWatchInterval:     "9s",
			StarTTL:              "1s",
			SelfUpdateChannel:    "rc",
			ExtractMaxBytes:      1,
		},
		Search: Search{
			PerProviderLimit: 1,
			FetchConcurrency: 1,
			ProviderTimeout:  "1s",
			Unmarked:         SearchUnmarked{MinStars: 1, ProbeLimit: 1},
		},
		Auth:      Auth{PairingCodeTTL: "1s", RedeemRateLimit: 1, RedeemRateWindow: "1s"},
		Downloads: Downloads{History: 1, ProgressInterval: "1s"},
		Output:    Output{MaxBytes: 1024},
		Recommendation: Recommendation{
			Enabled:         false,
			RefreshInterval: "1s",
			CandidateBudget: 1,
			MinEntries:      1,
		},
	}
}

func TestKeys_CoverEveryDocumentedSetting(
	t *testing.T,
) {
	assert.ElementsMatch(t, []string{
		"netbridge.enabled",
		"netbridge.ephemeral_port_start",
		"netbridge.ephemeral_port_end",
		"netbridge.lease",
		"api.host",
		"logger.enabled",
		"logger.level",
		"manifold.fetch_timeout",
		"manifold.fletcher.enabled",
		"vault.sweep_interval",
		"vault.ttl",
		"vault.index_ttl",
		"arrows.auto_retry.enabled",
		"arrows.auto_retry.retries",
		"arrows.version_check_ttl",
		"arrows.version_check_interval",
		"arrows.app_watch_interval",
		"arrows.star_ttl",
		"arrows.self_update_channel",
		"arrows.extract_max_bytes",
		"search.per_provider_limit",
		"search.fetch_concurrency",
		"search.provider_timeout",
		"search.unmarked.min_stars",
		"search.unmarked.probe_limit",
		"auth.pairing_code_ttl",
		"auth.redeem_rate_limit",
		"auth.redeem_rate_window",
		"downloads.history",
		"downloads.progress_interval",
		"output.max_bytes",
		"recommendation.enabled",
		"recommendation.refresh_interval",
		"recommendation.candidate_budget",
		"recommendation.min_entries",
	}, Keys())
}

func TestDiffering_ObservesEveryField(t *testing.T) {
	assert.ElementsMatch(t, Keys(), Differing(Defaults(), changedConfig()))
}

func TestDiffering_IdenticalConfigsYieldNothing(t *testing.T) {
	assert.Empty(t, Differing(Defaults(), Defaults()))
}

func TestRestoreField_IsPerField(t *testing.T) {
	for _, key := range Keys() {
		t.Run(key, func(t *testing.T) {
			data := changedConfig()
			RestoreField(&data, Defaults(), key)

			assert.Equal(t, []string{key}, Differing(data, changedConfig()))
		})
	}
}

func TestRestoreField_UnknownKeyIsIgnored(t *testing.T) {
	data := changedConfig()
	RestoreField(&data, Defaults(), "not.a.real.key")

	assert.Equal(t, changedConfig(), data)
}

// Every rule lives in a validate tag, and an unregistered tag makes the
// validator panic on first use. Validating the defaults therefore proves both
// that the shipped configuration is usable and that no tag is misspelled.
func TestValidate_DefaultsAreValid(t *testing.T) {
	assert.Empty(t, Validate(Defaults()))
}

func TestSetField_DecodesEveryType(
	t *testing.T,
) {
	testCases := []struct {
		key  string
		raw  string
		want func(ConfigData) bool
	}{
		{
			key: "netbridge.enabled",
			raw: "false",
			want: func(
				c ConfigData,
			) bool {
				return !c.Netbridge.Enabled
			},
		},
		{
			key: "netbridge.ephemeral_port_start",
			raw: "50000",
			want: func(
				c ConfigData,
			) bool {
				return c.Netbridge.EphemeralPortStart == 50000
			},
		},
		{
			key: "logger.level",
			raw: `"debug"`,
			want: func(
				c ConfigData,
			) bool {
				return c.Logger.Level == "debug"
			},
		},
		{
			key: "arrows.auto_retry.retries",
			raw: "9",
			want: func(
				c ConfigData,
			) bool {
				return c.Arrows.AutoRetry.Retries == 9
			},
		},
		{
			key: "arrows.version_check_ttl",
			raw: `"2h"`,
			want: func(
				c ConfigData,
			) bool {
				return c.Arrows.VersionCheckTTL == "2h"
			},
		},
		{
			key: "arrows.version_check_interval",
			raw: `"0s"`,
			want: func(
				c ConfigData,
			) bool {
				return c.Arrows.VersionCheckInterval == "0s"
			},
		},
		{
			key: "arrows.app_watch_interval",
			raw: `"0s"`,
			want: func(
				c ConfigData,
			) bool {
				return c.Arrows.AppWatchInterval == "0s"
			},
		},
		{
			key: "arrows.star_ttl",
			raw: `"12h"`,
			want: func(
				c ConfigData,
			) bool {
				return c.Arrows.StarTTL == "12h"
			},
		},
		{
			key: "manifold.fletcher.enabled",
			raw: "true",
			want: func(
				c ConfigData,
			) bool {
				return c.Manifold.Fletcher.Enabled
			},
		},
		{
			key: "search.unmarked.min_stars",
			raw: "0",
			want: func(
				c ConfigData,
			) bool {
				return c.Search.Unmarked.MinStars == 0
			},
		},
		{
			key: "arrows.extract_max_bytes",
			raw: "1073741824",
			want: func(
				c ConfigData,
			) bool {
				return c.Arrows.ExtractMaxBytes == 1073741824
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.key, func(
			t *testing.T,
		) {
			data := Defaults()
			require.NoError(t, SetField(&data, Defaults(), tc.key, json.RawMessage(tc.raw)))
			assert.True(t, tc.want(data))
		})
	}
}

func TestSetField_NullRestoresDefault(t *testing.T) {
	data := changedConfig()

	require.NoError(t, SetField(&data, Defaults(), "vault.ttl", json.RawMessage("null")))

	assert.Equal(t, Defaults().Vault.TTL, data.Vault.TTL)
	assert.Equal(t, changedConfig().Logger.Level, data.Logger.Level)
}

func TestSetField_UnknownKeyReturnsError(t *testing.T) {
	data := Defaults()

	err := SetField(&data, Defaults(), "netbrige.enabled", json.RawMessage("true"))

	require.Error(t, err)
	assert.Equal(t, Defaults(), data)
}

func TestSetField_WrongTypeReturnsError(t *testing.T) {
	data := Defaults()

	err := SetField(&data, Defaults(), "netbridge.ephemeral_port_start", json.RawMessage(`"abc"`))

	require.Error(t, err)
	assert.Equal(t, Defaults(), data)
}

func TestValidate_ReportsOffendingKey(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		corrupt func(*ConfigData)
		wantKey string
	}{
		{"port start", func(
			c *ConfigData,
		) {
			c.Netbridge.EphemeralPortStart = 0
		}, "netbridge.ephemeral_port_start"},
		{"port end", func(
			c *ConfigData,
		) {
			c.Netbridge.EphemeralPortEnd = 70000
		}, "netbridge.ephemeral_port_end"},
		{"lease", func(
			c *ConfigData,
		) {
			c.Netbridge.Lease = "0s"
		}, "netbridge.lease"},
		{"host", func(
			c *ConfigData,
		) {
			c.API.Host = "http://nope"
		}, "api.host"},
		{"level", func(
			c *ConfigData,
		) {
			c.Logger.Level = "waarn"
		}, "logger.level"},
		{"fetch timeout", func(
			c *ConfigData,
		) {
			c.Manifold.FetchTimeout = "banana"
		}, "manifold.fetch_timeout"},
		{"sweep interval", func(
			c *ConfigData,
		) {
			c.Vault.SweepInterval = "0s"
		}, "vault.sweep_interval"},
		{"ttl", func(
			c *ConfigData,
		) {
			c.Vault.TTL = "-1h"
		}, "vault.ttl"},
		{"index ttl", func(
			c *ConfigData,
		) {
			c.Vault.IndexTTL = ""
		}, "vault.index_ttl"},
		{"retries", func(
			c *ConfigData,
		) {
			c.Arrows.AutoRetry.Retries = -1
		}, "arrows.auto_retry.retries"},
		{"version check ttl", func(
			c *ConfigData,
		) {
			c.Arrows.VersionCheckTTL = ""
		}, "arrows.version_check_ttl"},
		{"version check interval", func(
			c *ConfigData,
		) {
			c.Arrows.VersionCheckInterval = "-1h"
		}, "arrows.version_check_interval"},
		{"version check interval unreadable", func(
			c *ConfigData,
		) {
			c.Arrows.VersionCheckInterval = "often"
		}, "arrows.version_check_interval"},
		{"app watch interval", func(
			c *ConfigData,
		) {
			c.Arrows.AppWatchInterval = "-5s"
		}, "arrows.app_watch_interval"},
		{"star ttl", func(
			c *ConfigData,
		) {
			c.Arrows.StarTTL = "0s"
		}, "arrows.star_ttl"},
		{"extract max bytes", func(
			c *ConfigData,
		) {
			c.Arrows.ExtractMaxBytes = 0
		}, "arrows.extract_max_bytes"},
		{"output max bytes", func(
			c *ConfigData,
		) {
			c.Output.MaxBytes = 1
		}, "output.max_bytes"},
		{"per provider limit", func(
			c *ConfigData,
		) {
			c.Search.PerProviderLimit = 0
		}, "search.per_provider_limit"},
		{"fetch concurrency", func(
			c *ConfigData,
		) {
			c.Search.FetchConcurrency = 0
		}, "search.fetch_concurrency"},
		{"provider timeout", func(
			c *ConfigData,
		) {
			c.Search.ProviderTimeout = "soon"
		}, "search.provider_timeout"},
		{"unmarked min stars", func(
			c *ConfigData,
		) {
			c.Search.Unmarked.MinStars = -1
		}, "search.unmarked.min_stars"},
		{"unmarked probe limit", func(
			c *ConfigData,
		) {
			c.Search.Unmarked.ProbeLimit = 0
		}, "search.unmarked.probe_limit"},
		{"pairing code ttl", func(
			c *ConfigData,
		) {
			c.Auth.PairingCodeTTL = "soon"
		}, "auth.pairing_code_ttl"},
		{"redeem rate limit", func(
			c *ConfigData,
		) {
			c.Auth.RedeemRateLimit = 0
		}, "auth.redeem_rate_limit"},
		{"redeem rate window", func(
			c *ConfigData,
		) {
			c.Auth.RedeemRateWindow = "soon"
		}, "auth.redeem_rate_window"},
		{"downloads history", func(
			c *ConfigData,
		) {
			c.Downloads.History = 0
		}, "downloads.history"},
		{"downloads progress interval", func(
			c *ConfigData,
		) {
			c.Downloads.ProgressInterval = "soon"
		}, "downloads.progress_interval"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			data := Defaults()
			tc.corrupt(&data)

			errs := Validate(data)
			require.Len(t, errs, 1)
			assert.Equal(t, tc.wantKey, errs[0].Key)
			assert.NotEmpty(t, errs[0].Message)
		})
	}
}

func TestValidate_PortRangeInverted(t *testing.T) {
	data := Defaults()
	data.Netbridge.EphemeralPortStart = 50000
	data.Netbridge.EphemeralPortEnd = 40000

	errs := Validate(data)

	require.Len(t, errs, 1)
	assert.Equal(t, "netbridge.ephemeral_port_end", errs[0].Key)
}

func TestValidate_BooleansNeverReported(t *testing.T) {
	data := Defaults()
	data.Netbridge.Enabled = false
	data.Logger.Enabled = false
	data.Arrows.AutoRetry.Enabled = false

	assert.Empty(t, Validate(data))
}

// Every non-struct field of ConfigData must be reachable through Keys. A field
// of an unsupported kind is skipped by walk, so it would validate, patch and
// persist as though it did not exist; this fails the moment one is added.
func TestKeys_ReachEveryLeafOfConfigData(t *testing.T) {
	var leaves []string
	collectLeaves(reflect.TypeOf(ConfigData{}), "", &leaves)

	assert.ElementsMatch(t, leaves, Keys(),
		"a ConfigData field is not reachable through Keys; is its type one of bool, int, int64 or string?")
}

func collectLeaves(t reflect.Type, prefix string, out *[]string) {
	for i := range t.NumField() {
		f := t.Field(i)

		name, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if name == "" || name == "-" {
			continue
		}

		if prefix != "" {
			name = prefix + "." + name
		}

		if f.Type.Kind() == reflect.Struct {
			collectLeaves(f.Type, name, out)
			continue
		}

		if f.Type.Kind() == reflect.Slice {
			continue
		}

		*out = append(*out, name)
	}
}
