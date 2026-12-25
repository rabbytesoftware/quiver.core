//go:build integration

package kit

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type HeldStep struct {
	begun string
	letGo string
}

func NotHeld() HeldStep {
	return HeldStep{begun: os.DevNull, letGo: os.DevNull}
}

func (h HeldStep) Vars() map[string]string {
	return map[string]string{"BEGUN": h.begun, "LET_GO": h.letGo}
}

func (h HeldStep) In(
	manifest []byte,
) []byte {
	const nowhere = "default: /dev/null"
	held := strings.Replace(string(manifest), nowhere, "default: "+h.begun, 1)
	return []byte(strings.Replace(held, nowhere, "default: "+h.letGo, 1))
}

func (h HeldStep) WaitBegun(
	t *testing.T,
) {
	t.Helper()
	said, err := os.ReadFile(h.begun)
	require.NoError(t, err)
	require.Equal(t, "begun\n", string(said))
}

func (h HeldStep) LetGo(
	t *testing.T,
) {
	t.Helper()
	require.NoError(t, os.WriteFile(h.letGo, []byte("go\n"), 0o600))
}
