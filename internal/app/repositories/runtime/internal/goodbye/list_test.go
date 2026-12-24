package goodbye_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/goodbye"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestList_AreTakenOnce(
	t *testing.T,
) {
	l := goodbye.List{}
	l.Add("a/one@v1")
	l.Add("a/two@v1")

	assert.Equal(t, []domain.Namespace{"a/one@v1", "a/two@v1"}, l.Take())
	assert.Empty(t, l.Take())
}
