package browser

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsInterpreter_WhateverItsVersion(
	t *testing.T,
) {
	for _, name := range []string{"sh", "bash", "python3", "python3.13", "perl5.40", "node", "wine-10.0", "CMD.EXE", "rundll32.exe"} {
		assert.True(t, isInterpreter(filepath.Join("bin", name)), name)
	}
	for _, name := range []string{"firefox", "chrome", "browser.exe", "shell-browser", ""} {
		assert.False(t, isInterpreter(filepath.Join("bin", name)), name)
	}
}
