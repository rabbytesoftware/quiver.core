package vault

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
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
	name := FolderName(domain.Namespace("github.com/acme/tool@" + strings.Repeat("a", pathsafe.LongestName)))

	assert.Len(t, name, pathsafe.LongestWritten)
}

func TestIsFolderName(
	t *testing.T,
) {
	testCases := []struct {
		name string
		made string
		want bool
	}{
		{"a release", FolderName("github.com/acme/tool@v1.2.0"), true},
		{"a branch with a slash", FolderName("github.com/acme/tool@feat/X"), true},
		{"an owner with a tilde", FolderName("git.sr.ht/~acme/tool@v1"), true},
		{"a long selector", FolderName(domain.Namespace("github.com/acme/tool@" + strings.Repeat("a", pathsafe.LongestName))), true},
		{"a folder of somebody else", "photos", false},
		{"a hidden file", ".DS_Store", false},
		{"a namespace nobody escaped", "github.com/acme/tool@v1", false},
		{"another spelling of a name", "github.com%2facme%2ftool@v1", false},
		{"an escape that is not one", "github.com%2Facme%2", false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, IsFolderName(tc.made))
		})
	}
}

func TestFolderNames(
	t *testing.T,
) {
	tests := []struct {
		name string
		ns   domain.Namespace
		want []string
	}{
		{name: "one name", ns: stableRow, want: []string{"github.com/u/r@stable"}},
		{name: "an earlier name", ns: innerRow, want: []string{"github.com/u/r@release%2F1", "github.com/u/r@release/1"}},
		{
			name: "a name that climbs is none",
			ns:   "github.com/u/r@x/../y",
			want: []string{"github.com/u/r@x%2F..%2Fy", "github.com/u/r@x/.%2E/y"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, folderNames(tt.ns))
			assert.Equal(t, tt.want[1:], earlierFolderNames(tt.ns))
		})
	}
}
