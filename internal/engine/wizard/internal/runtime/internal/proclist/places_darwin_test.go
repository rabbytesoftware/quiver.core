//go:build darwin

package proclist

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestArgumentsIn_AreTheOnesThatAreCounted(
	t *testing.T,
) {
	tests := map[string]struct {
		raw  string
		want []string
	}{
		"with an environment behind them": {"\x02\x00\x00\x00/bin/sh\x00\x00\x00sh\x00/opt/x\x00PATH=/bin\x00", []string{"sh", "/opt/x"}},
		"fewer than counted":              {"\x05\x00\x00\x00/bin/sh\x00sh", []string{"sh"}},
		"no answer":                       {"\x02", nil},
	}
	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, argumentsIn([]byte(tc.raw)))
		})
	}
}
