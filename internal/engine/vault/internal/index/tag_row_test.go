package index

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestArrowTagRow_TableName(
	t *testing.T,
) {
	assert.Equal(t, "vault_arrow_tags", arrowTagRow{}.TableName())
}
