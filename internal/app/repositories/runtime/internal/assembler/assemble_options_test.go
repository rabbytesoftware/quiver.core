package assembler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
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

type namedVariables struct{}

func (namedVariables) Resolve(
	context.Context,
	domain.Namespace,
	*domain.Arrow,
	string,
	[]domainStep.Step,
	map[string]string,
) (map[string]string, error) {
	return map[string]string{"FROM": "resolve"}, nil
}

func (namedVariables) Preview(
	context.Context,
	domain.Namespace,
	*domain.Arrow,
	string,
	[]domainStep.Step,
	map[string]string,
) (map[string]string, error) {
	return map[string]string{"FROM": "preview"}, nil
}

func TestAssembleOptions_ResolverOf_ClaimingNothingPreviews(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		options assembleOptions
		want    string
	}{
		{name: "a run", want: "resolve"},
		{name: "a preview", options: assembleOptions{claimsNothing: true}, want: "preview"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resolve := tc.options.resolverOf(namedVariables{})

			vars, err := resolve(t.Context(), "github.com/acme/app@v1", nil, domain.MethodInstall, nil, nil)

			require.NoError(t, err)
			assert.Equal(t, map[string]string{"FROM": tc.want}, vars)
		})
	}
}

func (namedVariables) DependencyFolders(
	context.Context,
	domain.Target,
) map[string]domain.Namespace {
	return nil
}
