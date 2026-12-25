package arrow_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

type askedWizard struct {
	wizard.Wizard
	asked []wizard.RunRequest
}

func (w *askedWizard) Probe(
	_ context.Context,
	req wizard.RunRequest,
) error {
	w.asked = append(w.asked, req)
	return wizard.ErrVacuousProbe
}

func TestProbeWith_AsksTheWizard(
	t *testing.T,
) {
	const ns = domain.Namespace("github.com/user/repo@v1")
	steps := domainStep.StepList{domainStep.NewRunStep("Detect", "true", false, "5s", true)}
	vars := map[string]string{"A": "1"}
	w := &askedWizard{}

	err := arrow.ProbeWith(w)(context.Background(), ns, steps, vars)

	require.ErrorIs(t, err, wizard.ErrVacuousProbe)
	assert.Equal(t, []wizard.RunRequest{{Namespace: ns, Variables: vars, Steps: steps}}, w.asked)
}
