package assemblerinternal_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

func TestManifestOf_TheOneOfTheOrderComesFirst(
	t *testing.T,
) {
	recorded, ordered := &domain.Arrow{Readme: "recorded"}, &domain.Arrow{Readme: "ordered"}
	getArrow := assemblerinternal.GetArrowFn(func(
		context.Context,
		domain.Namespace,
	) (*domain.Arrow, error) {
		return recorded, assert.AnError
	})

	fromRow, rowErr := getArrow.ManifestOf(t.Context(), domainRuntime.RunOrder{})
	fromOrder, orderErr := getArrow.ManifestOf(t.Context(), domainRuntime.RunOrder{Manifest: ordered})

	assert.Same(t, recorded, fromRow)
	assert.ErrorIs(t, rowErr, assert.AnError)
	assert.Same(t, ordered, fromOrder)
	assert.NoError(t, orderErr)
}
