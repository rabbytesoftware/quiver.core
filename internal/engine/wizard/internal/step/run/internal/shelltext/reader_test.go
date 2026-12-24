package shelltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func readAll(
	r *reader,
) (read string) {
	for !r.isAtEnd() {
		next := r.next()
		read += next.text
		r.follow(next)
	}
	return read
}

func TestReader_KnowsWhereEachPartStands(
	t *testing.T,
) {
	testCases := []struct {
		name string
		text string
		want kind
	}{
		{"nothing before", "", command},
		{"open double quotes", `echo "`, double},
		{"closed double quotes", `echo "x"`, command},
		{"open single quotes", `echo '"`, single},
		{"a command in quotes", `echo "$(`, command},
		{"backticks in quotes", "echo \"`", backtick},
		{"closed backticks in quotes", "echo \"`x`", double},
		{"a comment", "echo # it's", comment},
		{"after a comment", "echo # it's\n", command},
		{"a document", "cat <<END\n", document},
		{"a quoted document", "cat <<'END'\n", quotedDocument},
		{"after a document", "cat <<END\nx\nEND", command},
		{"a shift", "echo $((1<<2))\n", command},
		{"a shift as a command", "((x<<2))\n", command},
		{"open arithmetic", "echo $((1+(2)", command},
		{"brackets without an end", "((x", command},
		{"an escaped quote", `echo \"`, command},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := newReader(tc.text)

			assert.Equal(t, tc.text, readAll(r))
			assert.Equal(t, tc.want, r.top().kind)
		})
	}
}
