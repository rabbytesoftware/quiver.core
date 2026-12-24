package dto

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestPlatformNames(
	t *testing.T,
) {
	testCases := []struct {
		name string
		oses []domain.OS
		want []string
	}{
		{name: "none is an empty list", want: []string{}},
		{name: "in the order given", oses: []domain.OS{domain.OSLinuxAMD64, domain.OSDarwinARM64}, want: []string{"linux/amd64", "darwin/arm64"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, platformNames(tc.oses))
		})
	}
}
