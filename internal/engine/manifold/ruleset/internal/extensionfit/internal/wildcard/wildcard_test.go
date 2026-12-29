package wildcard_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/internal/extensionfit/internal/wildcard"
)

func TestFits(
	t *testing.T,
) {
	testCases := []struct {
		text    string
		written string
		want    bool
	}{
		{text: "add *", written: "add jira", want: true},
		{text: "add *", written: "add jira-1.2_x+y@z:a=b", want: true},
		{text: "add *", written: "add ${REF}", want: true},
		{text: "add *", written: "add jira-${REF}.zip", want: true},
		{text: "add *", written: "add 1.", want: true},
		{text: "a.b", written: "a.b", want: true},
		{text: "*/*", written: "a/b", want: true},
		{text: "${PARENT_PATH}/x *", written: "${PARENT_PATH}/x y", want: true},
		{text: "a.b", written: "axb"},
		{text: "add *", written: "add "},
		{text: "add *", written: "add a b"},
		{text: "add *", written: "add a/b"},
		{text: "add *", written: `add a\b`},
		{text: "add *", written: "add -rf"},
		{text: "add *", written: "add .."},
		{text: "add *", written: "add a..b"},
		{text: "add *", written: "add a;id"},
		{text: "add *", written: "add $(id)"},
		{text: "add *", written: "add ${OTHER}"},
		{text: "add *", written: "add ${github.com/a/b.VALUE}"},
		{text: "add *", written: "add a\n"},
		{text: "add *", written: "sudo add a"},
		{text: "add *", written: "add a extra"},
		{text: "add *", written: "ADD a"},
	}
	for _, tc := range testCases {
		t.Run(tc.text+" <- "+tc.written, func(t *testing.T) {
			assert.Equal(t, tc.want, wildcard.Fits(tc.text, tc.written, []string{"REF"}))
		})
	}
}
