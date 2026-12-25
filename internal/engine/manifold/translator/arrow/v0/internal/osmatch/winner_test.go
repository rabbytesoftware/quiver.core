package osmatch

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestWinner_Against(
	t *testing.T,
) {
	testCases := []struct {
		name string
		from winner
		key  string
		want winner
	}{
		{name: "a first match leads", key: "*", want: winner{key: "*", rank: 1}},
		{name: "a key of another os changes nothing", from: winner{key: "*", rank: 1}, key: "darwin/*", want: winner{key: "*", rank: 1}},
		{name: "a less specific key changes nothing", from: winner{key: "linux/*", rank: 2}, key: "*", want: winner{key: "linux/*", rank: 2}},
		{name: "an equal key ties", from: winner{key: "linux/*", rank: 2}, key: "*/amd64", want: winner{key: "linux/*", tie: "*/amd64", rank: 2}},
		{
			name: "a more specific key clears the tie",
			from: winner{key: "linux/*", tie: "*/amd64", rank: 2},
			key:  "linux/amd64",
			want: winner{key: "linux/amd64", rank: 3},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.from.against(tc.key, domain.OSLinuxAMD64))
		})
	}
}
