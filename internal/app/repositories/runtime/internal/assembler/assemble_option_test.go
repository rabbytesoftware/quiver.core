package assembler_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestWithTargetRef(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ref  string
		want string
	}{
		{name: "the target of an update", ref: "v1.3.0", want: "v1.3.0"},
		{name: "none", want: "v1.2.0"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			arrow := testArrowWithInstall()
			arrow.Resolved = domain.Resolved{Ref: "v1.2.0", Commit: "abc"}
			asm := assembler.New(finding(arrow), finding(arrow), newTestAsynxRuntime(t), nil, &mocks.Netbridge{}, nil, testOs())

			resolved, err := asm.Assemble(t.Context(), arrow.Namespace, domain.MethodInstall, nil, assembler.WithTargetRef(tc.ref))

			require.NoError(t, err)
			assert.Equal(t, tc.want, resolved.Variables[domain.VarRef])
		})
	}
}
