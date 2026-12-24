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
		want  map[string]domain.Namespace
	}{
		{"the folder of each", &domain.Arrow{}, &mocks.Vault{WorkDirValue: "/quiver"}, map[string]domain.Namespace{"/quiver": "github.com/acme/service"}},
		{"none without a vault", &domain.Arrow{}, nil, map[string]domain.Namespace{}},
		{"none of a dependency without a row", nil, &mocks.Vault{WorkDirValue: "/quiver"}, map[string]domain.Namespace{}},
		{"none that has no path", &domain.Arrow{}, &mocks.Vault{WorkDirErr: vault.ErrInvalidNamespace}, map[string]domain.Namespace{}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			variables := assemblerinternal.NewVariables(testGetArrow(tc.row), nil, tc.vault, nil, nil, domain.OSLinuxAMD64)

			assert.Equal(t, tc.want, variables.DependencyFolders(t.Context(), target))
		})
	}
}
