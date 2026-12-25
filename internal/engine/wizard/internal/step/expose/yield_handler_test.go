package expose

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step/naming"
)

type names struct {
	workdir string
	from    []string
	settled string
}

func (n *names) Settle(
	_ context.Context,
	workdir string,
) error {
	n.settled = workdir
	return assert.AnError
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

	require.ErrorIs(t, NewYieldHandler(yielded).Execute(t.Context(), request(), naming.Yield{}), assert.AnError)

	assert.Equal(t, &names{workdir: request().WorkDir}, yielded)
}
