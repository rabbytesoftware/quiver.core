package ownfolder_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionlimits/internal/ownfolder"
)

func TestIsInside(
	t *testing.T,
) {
	testCases := []struct {
		path string
		want bool
	}{
		{path: "", want: true},
		{path: "a", want: true},
		{path: "./a/b..c", want: true},
		{path: `a\b`, want: true},
		{path: "${INSTALL_PATH}", want: true},
		{path: "${INSTALL_PATH}/a", want: true},
		{path: `${WORKDIR}\a`, want: true},
		{path: "./a-${REF}.zip", want: true},
		{path: "/a"},
		{path: `\a`},
		{path: "C:/a"},
		{path: "c:a"},
		{path: ".."},
		{path: "a/../../b"},
		{path: `a\..\b`},
		{path: "a/.. /b"},
		{path: "a/.../b"},
		{path: "${INSTALL_PATH}/../b"},
		{path: "${INSTALL_PATH}b"},
		{path: "a/${INSTALL_PATH}"},
		{path: "${PARENT_PATH}/a"},
		{path: "a/${PORT}"},
		{path: "${github.com/acme/tool.INSTALL_PATH}/a"},
	}
	for _, tc := range testCases {
		t.Run(tc.path, func(t *testing.T) {
			assert.Equal(t, tc.want, ownfolder.IsInside(tc.path, []string{"REF"}))
		})
	}
}
