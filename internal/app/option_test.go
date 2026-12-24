package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWithChannel_SetsOption(t *testing.T) {
	cfg := appOpts{}
	WithChannel("beta")(&cfg)
	assert.Equal(t, "beta", cfg.channel)
}

func TestRepoOptions_CarryTheVersionCheckInterval(t *testing.T) {
	assert.Empty(t, repoOptions(appOpts{}))

	cfg := appOpts{}
	WithVersionCheckInterval(0)(&cfg)

	assert.Len(t, repoOptions(cfg), 1)
}

func TestWithVersionAndCommit_SetOptions(t *testing.T) {
	cfg := appOpts{}
	WithVersion("26.5.1")(&cfg)
	WithCommit("abc123")(&cfg)

	assert.Equal(t, "26.5.1", cfg.version)
	assert.Equal(t, "abc123", cfg.commit)
}
