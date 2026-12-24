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
	running := grant{network: home, until: now.Add(time.Second)}
	testCases := []struct {
		name    string
		arrange func(g *grants)
		on      network
		want    bool
	}{
		{name: "kept and running", arrange: func(g *grants) { g.keep(tcp, running) }, on: home, want: true},
		{name: "over at this moment", arrange: func(g *grants) { g.keep(tcp, grant{network: home, until: now}) }, on: home},
		{name: "dropped", arrange: func(g *grants) { g.keep(tcp, running); g.drop(tcp) }, on: home},
		{name: "never kept", arrange: func(*grants) {}, on: home},
		{name: "only the other protocol is kept", arrange: func(g *grants) { g.keep(udp, running) }, on: home},
		{name: "the computer has another address now", arrange: func(g *grants) { g.keep(tcp, running) }, on: network{client: "10.0.0.4", gateway: homeRouter}},
		{name: "another router", arrange: func(g *grants) { g.keep(tcp, running) }, on: network{client: ownIP, gateway: "192.168.1.254"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			added := newGrants()
			tc.arrange(added)

			assert.Equal(t, tc.want, added.runs(tcp, now, tc.on))
		})
	}
}
