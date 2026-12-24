package shelltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReadHereDocument(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		rest    string
		want    hereDocument
		written string
	}{
		{"plain", "<<END\nx", hereDocument{until: "END"}, "<<END"},
		{"after a space", "<< END; cat", hereDocument{until: "END"}, "<< END"},
		{"indented", "<<-END", hereDocument{until: "END", isIndented: true}, "<<-END"},
		{"quoted", "<<'END' x", hereDocument{until: "END", isQuoted: true}, "<<'END'"},
		{"quoted with a space", "<<'END OF' x", hereDocument{until: "END OF", isQuoted: true}, "<<'END OF'"},
		{"escaped", `<<\END`, hereDocument{until: "END", isQuoted: true}, `<<\END`},
		{"without a name", "<<", hereDocument{}, "<<"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			document, written := readHereDocument(tc.rest)

			assert.Equal(t, tc.want, document)
			assert.Equal(t, tc.written, written)
		})
	}
}
