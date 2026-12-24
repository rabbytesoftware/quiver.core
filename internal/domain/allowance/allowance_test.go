package allowance_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/allowance"
)

func TestAllowance_IsValid(
	t *testing.T,
) {
	testCases := []struct {
		name string
		in   allowance.Allowance
		want bool
	}{
		{name: "ports", in: "ports", want: true},
		{name: "dependencies", in: "dependencies", want: true},
		{name: "nothing", in: ""},
		{name: "another word", in: "expose"},
		{name: "another case", in: "Ports"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.in.IsValid())
		})
	}
}
