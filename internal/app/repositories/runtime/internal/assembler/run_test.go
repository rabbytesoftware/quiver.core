package assembler

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func TestRun_Leaves(
	t *testing.T,
) {
	testCases := map[string]bool{
		domain.MethodInstall:   false,
		domain.MethodUpdate:    false,
		domain.MethodExecute:   false,
		"backup":               false,
		domain.MethodStop:      true,
		domain.MethodUninstall: true,
	}
	for method, want := range testCases {
		t.Run(method, func(t *testing.T) {
			assert.Equal(t, want, run{method: method}.leaves())
		})
	}
}

func TestRun_WrittenLeavesOutWhatCoreAdds(
	t *testing.T,
) {
	start := domainStep.NewRunStep("start", "./start", false, "", true)
	steps := []domainStep.Step{domainStep.NewDependenciesStep("Resolve dependencies"), start}

	assert.Equal(t, []domainStep.Step{start}, run{steps: steps}.written())
	assert.Len(t, steps, 2)
}
