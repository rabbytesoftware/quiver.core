package repositories

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/selfarrow"
)

func TestWithVersionCheckInterval_KeepsTheGivenInterval(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		interval time.Duration
	}{
		{name: "an interval", interval: 3 * time.Hour},
		{name: "zero, which turns the sweep off", interval: 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg repoOpts

			WithVersionCheckInterval(tc.interval)(&cfg)

			assert.Equal(t, repoOpts{versionCheckInterval: &tc.interval}, cfg)
		})
	}
}

func TestWithBuild_KeepsTheGivenBuild(
	t *testing.T,
) {
	build := selfarrow.Build{Version: "stable-26.5", Commit: "c1", Channel: "stable"}
	cfg := repoOpts{}

	WithBuild(build)(&cfg)

	assert.Equal(t, repoOpts{build: build}, cfg)
}
