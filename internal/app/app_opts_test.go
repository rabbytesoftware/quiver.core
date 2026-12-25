package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRepoOptions_CarryTheVersionCheckInterval(
	t *testing.T,
) {
	assert.Empty(t, repoOptions(appOpts{}))

	cfg := appOpts{}
	WithVersionCheckInterval(0)(&cfg)

	assert.Len(t, repoOptions(cfg), 1)
}

func TestRepoOptions_CarryTheBuildThatHasAVersion(
	t *testing.T,
) {
	assert.Len(t, repoOptions(appOpts{version: "stable-26.5"}), 1)
}
