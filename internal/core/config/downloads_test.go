package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetDownloads_Defaults(
	t *testing.T,
) {
	resetForTesting()

	assert.Equal(t, Downloads{History: 50, ProgressInterval: "250ms"}, GetDownloads())
}
