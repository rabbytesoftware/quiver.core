//go:build linux

package browser

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStartedBy_SkipsWhatIsSetForIt(
	t *testing.T,
) {
	tests := map[string]string{
		"browser %u":                           "browser",
		"env A=1 B=/x /opt/browser/browser %u": "/opt/browser/browser",
		"A=1 browser":                          "browser",
		`"/opt/a browser/run" %u`:              "/opt/a browser/run",
		"":                                     "",
	}
	for line, want := range tests {
		assert.Equal(t, want, startedBy(line), line)
	}
}

func TestIsScript_ByItsFirstTwoBytes(
	t *testing.T,
) {
	folder := t.TempDir()

	assert.True(t, isScript(write(t, filepath.Join(folder, "script"), "#!/bin/sh")))
	assert.False(t, isScript(write(t, filepath.Join(folder, "program"), "\x7fELF")))
	assert.False(t, isScript(write(t, filepath.Join(folder, "empty"))))
	assert.False(t, isScript(filepath.Join(folder, "missing")))
}
