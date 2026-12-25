package expose

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

type names struct {
	workdir string
	from    []string
}

func (n *names) Yield(
	_ context.Context,
	workdir string,
) error {
	n.workdir = workdir
	return assert.AnError
}

func (n *names) Regain(
	_ context.Context,
	workdir string,
	from []string,
) error {
	n.workdir, n.from = workdir, from
	return assert.AnError
}

func TestYieldHandler_SetsTheNamesOfItsFolderAside(
	t *testing.T,
) {
	yielded := &names{}

	require.ErrorIs(t, NewYieldHandler(yielded).Execute(t.Context(), request(), domainstep.NewYieldStep()), assert.AnError)

	assert.Equal(t, &names{workdir: request().WorkDir}, yielded)
}
