package plainname_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit/internal/plainname"
)

func TestPlainName(
	t *testing.T,
) {
	testCases := []struct {
		name string
		in   string
		want bool
	}{
		{name: "a name", in: "JIRA_PORT2", want: true},
		{name: "nothing", in: ""},
		{name: "a digit first", in: "2PORT"},
		{name: "a command inside", in: "x}; id; ${y"},
		{name: "a line end", in: "PORT\n"},
		{name: "a value of another arrow", in: "github.com/acme/tool.BIN"},
		{name: "the folder of the parent", in: "PARENT_PATH"},
		{name: "the version", in: "REF"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, plainname.PlainName(tc.in))
		})
	}
}
