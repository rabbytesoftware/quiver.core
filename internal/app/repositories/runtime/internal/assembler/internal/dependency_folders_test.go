package assemblerinternal_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestDependencyFolders(
	t *testing.T,
) {
	target := domain.Target{
		Tools:    []domain.DependencyEdge{{Namespace: "github.com/acme/tool"}},
		Services: []domain.DependencyEdge{{Namespace: "github.com/acme/service"}},
	}
	testCases := []struct {
		name  string
		row   *domain.Arrow
		vault vault.Vault
		want  []string
	}{
		{"one for each", &domain.Arrow{}, &mocks.Vault{WorkDirValue: "/quiver"}, []string{"/quiver", "/quiver"}},
		{"none without a vault", &domain.Arrow{}, nil, []string{}},
		{"none of a dependency without a row", nil, &mocks.Vault{WorkDirValue: "/quiver"}, []string{}},
		{"none that has no path", &domain.Arrow{}, &mocks.Vault{WorkDirErr: vault.ErrInvalidNamespace}, []string{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			variables := assemblerinternal.NewVariables(testGetArrow(tc.row), nil, tc.vault, nil, nil, domain.OSLinuxAMD64)

			assert.Equal(t, tc.want, variables.DependencyFolders(t.Context(), target))
		})
	}
}
