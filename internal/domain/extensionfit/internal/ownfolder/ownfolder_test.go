package ownfolder_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit/internal/ownfolder"
)

func TestIsInside(
	t *testing.T,
) {
	testCases := []struct {
		name string
		path string
		want bool
	}{
		{name: "a file", path: "jira.crowbar-ext", want: true},
		{name: "a file from here", path: "./jira.crowbar-ext", want: true},
		{name: "a file in a folder", path: "files/jira", want: true},
		{name: "the folder itself", path: "", want: true},
		{name: "the install folder", path: "${INSTALL_PATH}", want: true},
		{name: "a file in the install folder", path: "${INSTALL_PATH}/jira", want: true},
		{name: "a file in the install folder on windows", path: `${INSTALL_PATH}\jira`, want: true},
		{name: "a file in the work folder", path: "${WORKDIR}/jira", want: true},
		{name: "a name to fill in", path: "./jira-${REF}", want: true},
		{name: "dots in a name", path: "./jira..old", want: true},
		{name: "a hidden file", path: ".jira", want: true},
		{name: "the folder above", path: "../jira"},
		{name: "the folder above on windows", path: `..\jira`},
		{name: "the folder above alone", path: ".."},
		{name: "above from inside", path: "files/../../jira"},
		{name: "above from the install folder", path: "${INSTALL_PATH}/../jira"},
		{name: "above with a space windows drops", path: ".. /jira"},
		{name: "above with a dot windows drops", path: ".../jira"},
		{name: "a full path", path: "/etc/passwd"},
		{name: "a full path on windows", path: `C:\Windows\jira`},
		{name: "a drive", path: "C:jira"},
		{name: "another computer", path: `\\host\share`},
		{name: "a folder beside the install folder", path: "${INSTALL_PATH}-other/jira"},
		{name: "the install folder after dots", path: "..${INSTALL_PATH}/jira"},
		{name: "the folder of the parent", path: "${PARENT_PATH}/crowbar"},
		{name: "the program of an app", path: "${ARROW_APP}"},
		{name: "a value of another arrow", path: "${github.com/acme/tool.INSTALL_PATH}/x"},
		{name: "a name that is not closed", path: "${REF"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ownfolder.IsInside(tc.path, []string{"REF"}))
		})
	}
}
