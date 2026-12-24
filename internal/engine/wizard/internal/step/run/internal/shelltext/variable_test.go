package shelltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVariableOf(
	t *testing.T,
) {
	testCases := map[string]string{
		"REF":                  "REF",
		"_DATA_1":              "_DATA_1",
		"DIR:-/":               "DIR",
		"my-host.com/a/b.MARK": "my",
		"github.com/a/b.MARK":  "",
		"":                     "",
		"1":                    "",
		"@":                    "",
		"é":                    "",
	}
	for name, want := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, want, variableOf(name))
		})
	}
}
