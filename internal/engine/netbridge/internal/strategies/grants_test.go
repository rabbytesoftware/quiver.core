package strategies

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestGrants_Runs(
	t *testing.T,
) {
	now := time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
	tcp, udp := mapping{number: 8080, protocol: "TCP"}, mapping{number: 8080, protocol: "UDP"}
	const client = "192.168.1.20"
	running := grant{client: client, until: now.Add(time.Second)}
	addresses := []string{"10.0.0.4", client}
	testCases := []struct {
		name      string
		arrange   func(g *grants)
		addresses []string
		want      bool
	}{
		{name: "kept and running", arrange: func(g *grants) { g.keep(tcp, running) }, addresses: addresses, want: true},
		{name: "over at this moment", arrange: func(g *grants) { g.keep(tcp, grant{client: client, until: now}) }, addresses: addresses},
		{name: "dropped", arrange: func(g *grants) { g.keep(tcp, running); g.drop(tcp) }, addresses: addresses},
		{name: "never kept", arrange: func(*grants) {}, addresses: addresses},
		{name: "only the other protocol is kept", arrange: func(g *grants) { g.keep(udp, running) }, addresses: addresses},
		{name: "the computer has another address now", arrange: func(g *grants) { g.keep(tcp, running) }, addresses: []string{"10.0.0.4"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			added := newGrants()
			tc.arrange(added)

			assert.Equal(t, tc.want, added.runs(tcp, now, tc.addresses))
		})
	}
}
