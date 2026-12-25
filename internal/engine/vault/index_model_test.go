package vault

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestIndexMetaOf_AnExtension(
	t *testing.T,
) {
	arrow := domain.Arrow{
		ArrowMeta: domain.ArrowMeta{Name: "Jira"},
		Extends:   &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"},
	}

	want := IndexMeta{Arrow: arrow.ArrowMeta, OS: arrow.CompatibleOS(), Extends: "github.com/char2cs/crowbar", ExtensionType: "theme"}
	assert.Equal(t, want, IndexMetaOf(arrow))
}
