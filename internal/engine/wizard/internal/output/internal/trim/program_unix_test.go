//go:build darwin || linux

package trim_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func printingInto(
	t *testing.T,
	path string,
) *os.File {
	t.Helper()
	program, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = program.Close() })
	return program
}
