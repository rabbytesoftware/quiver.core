package index

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestArrowOSRow_TableName(
	t *testing.T,
) {
	assert.Equal(t, "vault_arrow_os", arrowOSRow{}.TableName())
}
