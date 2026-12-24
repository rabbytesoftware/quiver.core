package strategies

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestByteRangeOf(
	t *testing.T,
) {
	total := int64(100)
	testCases := []struct {
		header string
		want   byteRange
	}{
		{"bytes 40-99/100", byteRange{start: 40, total: &total}},
		{"bytes 40-99/*", byteRange{start: 40}},
		{"bytes */100", byteRange{start: unknownStart, total: &total}},
		{"bytes 40-99", byteRange{start: unknownStart}},
		{"bytes 40-99/many", byteRange{start: 40}},
		{"items 40-99/100", byteRange{start: unknownStart}},
		{"", byteRange{start: unknownStart}},
	}
	for _, tc := range testCases {
		t.Run(tc.header, func(t *testing.T) {
			assert.Equal(t, tc.want, byteRangeOf(http.Header{"Content-Range": {tc.header}}))
		})
	}
}

func TestMarkOf(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		header http.Header
		want   string
	}{
		{"a strong mark", http.Header{"Etag": {`"1"`}, "Last-Modified": {"Mon"}}, `"1"`},
		{"a weak mark cannot continue a file", http.Header{"Etag": {`W/"1"`}, "Last-Modified": {"Mon"}}, "Mon"},
		{"no mark", http.Header{}, ""},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, markOf(tc.header))
		})
	}
}
