package assembler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestAssembleOptionsOf_TakesEveryOption(
	t *testing.T,
) {
	manifest := &domain.Arrow{Namespace: "github.com/acme/app@v1"}

	assert.Equal(t, assembleOptions{}, assembleOptionsOf(nil))
	assert.Equal(t,
		assembleOptions{targetRef: "v2", manifest: manifest, claimsNothing: true},
		assembleOptionsOf([]AssembleOption{WithTargetRef("v2"), WithManifest(manifest), ClaimingNothing()}),
	)
}

func TestAssembleOptions_ArrowOf_PrefersTheManifestItWasGiven(
	t *testing.T,
) {
	recorded, given := &domain.Arrow{Readme: "recorded"}, &domain.Arrow{Readme: "given"}
	getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) { return recorded, nil }

	fromRow, err := assembleOptions{}.arrowOf(t.Context(), "github.com/acme/app@v1", getArrow)
	require.NoError(t, err)
	fromOption, err := assembleOptions{manifest: given}.arrowOf(t.Context(), "github.com/acme/app@v1", getArrow)
	require.NoError(t, err)

	assert.Same(t, recorded, fromRow)
	assert.Same(t, given, fromOption)
}

func TestAssembleOptions_ResourcesOf_ClaimingNothingKeepsOnlyTheNameOfTheFolder(
	t *testing.T,
) {
	v, ports := &mocks.Vault{}, &mocks.Netbridge{}
	service := &assemblerService{vault: v, netbridge: ports}

	assert.Equal(t, resources{vault: v, netbridge: ports}, assembleOptions{}.resourcesOf(service))
	assert.Equal(t, resources{vault: unmadeWorkDirs{Vault: v}}, assembleOptions{claimsNothing: true}.resourcesOf(service))
	assert.Equal(t, resources{}, assembleOptions{claimsNothing: true}.resourcesOf(&assemblerService{}))
}
