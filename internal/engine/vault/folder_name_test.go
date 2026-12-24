package vault

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestFolderName(
	t *testing.T,
) {
	testCases := []struct {
		name string
		ns   domain.Namespace
		want string
	}{
		{"a release", "github.com/acme/tool@v1.2.0", "github.com%2Facme%2Ftool@v1.2.0"},
		{"a branch with a slash", "github.com/acme/tool@feat/x", "github.com%2Facme%2Ftool@feat%2Fx"},
		{"a selector that differs only by case", "github.com/acme/tool@Beta", "github.com%2Facme%2Ftool@%42eta"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, FolderName(tc.ns))
		})
	}
}

func TestFolderName_LongSelector_IsCut(
	t *testing.T,
) {
	name := FolderName(domain.Namespace("github.com/acme/tool@" + strings.Repeat("a", maxComponentLen)))

	assert.Len(t, name, maxNameLen)
}
