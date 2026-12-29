//go:build integration && windows

package kit

import "testing"

func Pipes(
	t *testing.T,
	_ ...string,
) string {
	t.Helper()
	t.Skip("the programs of this test wait at named pipes in a folder, which windows does not have")
	return ""
}
