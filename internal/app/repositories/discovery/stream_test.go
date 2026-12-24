package discovery

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestStream_Send(
	t *testing.T,
) {
	onlyThemes := func(arrow domain.Arrow) bool { return arrow.Name == "theme" }
	testCases := []struct {
		name     string
		wanted   func(domain.Arrow) bool
		arrow    string
		want     bool
		wantSent int
	}{
		{name: "every arrow", wanted: everyArrow, arrow: "plugin", want: true, wantSent: 1},
		{name: "one that is wanted", wanted: onlyThemes, arrow: "theme", want: true, wantSent: 1},
		{name: "one that is not wanted", wanted: onlyThemes, arrow: "plugin"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := Result{Arrow: domain.Arrow{ArrowMeta: domain.ArrowMeta{Name: tc.arrow}}}
			var sent []Result

			assert.Equal(t, tc.want, newStream(func(r Result) { sent = append(sent, r) }, tc.wanted).send(result))
			assert.Equal(t, tc.want, newStream(nil, tc.wanted).send(result))
			assert.Len(t, sent, tc.wantSent)
		})
	}
}
