package output_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/output"
)

func TestRequestFrom_Query_HasDefaultsAndALimit(
	t *testing.T,
) {
	tests := map[string]struct {
		method string
		tail   string
		want   output.Request
	}{
		"nothing given":   {"", "", output.Request{Method: "_execute", Lines: 200}},
		"both given":      {"backup", "20", output.Request{Method: "backup", Lines: 20}},
		"no lines at all": {"install", "0", output.Request{Method: "_install", Lines: 0}},
		"too many lines":  {"execute", "5001", output.Request{Method: "_execute", Lines: 5000}},
		"less than none":  {"execute", "-1", output.Request{Method: "_execute", Lines: 200}},
		"not a number":    {"execute", "all", output.Request{Method: "_execute", Lines: 200}},
		"the stored name": {"_execute", "1", output.Request{Method: "_execute", Lines: 1}},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, output.RequestFrom(tc.method, tc.tail))
		})
	}
}
