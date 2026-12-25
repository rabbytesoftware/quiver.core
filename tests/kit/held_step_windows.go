//go:build integration && windows

package kit

import "testing"

func NewHeldStep(
	t *testing.T,
) HeldStep {
	t.Helper()
	t.Skip("a step's shell can't open a pipe of the test on Windows")
	return HeldStep{}
}
