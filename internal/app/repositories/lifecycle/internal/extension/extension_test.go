package extension

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtension_JoinsAParentAndLeavesWithIt(
	t *testing.T,
) {
	family := newAdmissionFamily()
	extensions := family.extensions()

	require.NoError(t, extensions.JoinParent(t.Context(), maps))
	require.NoError(t, family.remove(t.Context(), extensions))

	assert.Equal(t, []string{linkMaps, wantServer, uninstallMaps, uninstallSkins, "leave"}, family.recorded())
}
