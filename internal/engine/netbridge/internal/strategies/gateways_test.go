package strategies

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const homeRouter = "192.168.1.1"

var home = network{client: ownIP, gateway: homeRouter}

type surroundings struct {
	ips      []string
	found    []internetGateway
	err      error
	searches int
}

func athome(
	igds ...upnpIGD,
) *surroundings {
	s := &surroundings{ips: []string{"10.0.0.4", ownIP}}
	s.reach(homeRouter, igds...)
	return s
}

func (s *surroundings) reach(
	router string,
	igds ...upnpIGD,
) {
	s.found = nil
	for _, igd := range igds {
		s.found = append(s.found, internetGateway{upnpIGD: igd, network: network{client: ownIP, gateway: router}})
	}
}

func (s *surroundings) search(
	context.Context,
) ([]internetGateway, error) {
	s.searches++
	return s.found, s.err
}

func (s *surroundings) addresses() ([]string, error) {
	return s.ips, s.err
}

func TestGateways_AreSearchedForOnlyWhenNoneIsKnown(
	t *testing.T,
) {
	first, second := &mockUPnPIGD{}, &mockUPnPIGD{}
	testCases := []struct {
		name     string
		then     func(around *surroundings, g *gateways, known internetGateway)
		searches int
	}{
		{name: "one that is known", then: func(*surroundings, *gateways, internetGateway) {}, searches: 1},
		{name: "one that didn't answer", searches: 2, then: func(_ *surroundings, g *gateways, known internetGateway) { g.doubt(known) }},
		{name: "one from before that didn't answer", searches: 1, then: func(_ *surroundings, g *gateways, _ internetGateway) {
			g.doubt(internetGateway{upnpIGD: second, network: home})
		}},
		{name: "one found where it was that still doesn't answer", searches: 2, then: silentTwice},
		{name: "a new look at one that doesn't answer", searches: 4, then: func(around *surroundings, g *gateways, known internetGateway) {
			silentTwice(around, g, known)
			_ = g.again(context.Background())
			g.doubt(known)
		}},
		{name: "another address of this computer", searches: 2, then: func(around *surroundings, _ *gateways, _ internetGateway) {
			around.ips = []string{"172.16.0.9"}
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			around := athome(first)
			g := newGateways(around.search, around.addresses)
			known, err := g.known(t.Context(), network{})
			require.NoError(t, err)

			tc.then(around, g, known)
			_, err = g.known(t.Context(), network{})

			require.NoError(t, err)
			assert.Equal(t, tc.searches, around.searches)
		})
	}
}

func silentTwice(
	_ *surroundings,
	g *gateways,
	known internetGateway,
) {
	g.doubt(known)
	_, _ = g.known(context.Background(), network{})
	g.doubt(known)
}

func TestGateways_AReplacedOneIsFoundWhenTheOldOneIsSilent(
	t *testing.T,
) {
	old, replacement := &mockUPnPIGD{}, &mockUPnPIGD{}
	around := athome(old)
	g := newGateways(around.search, around.addresses)
	known, err := g.known(t.Context(), network{})
	require.NoError(t, err)
	around.reach("192.168.1.254", replacement)
	g.doubt(known)

	found, err := g.known(t.Context(), network{})

	require.NoError(t, err)
	assert.Equal(t, internetGateway{upnpIGD: replacement, network: network{client: ownIP, gateway: "192.168.1.254"}}, found)
}

func onTwoCards() (first internetGateway, second internetGateway) {
	first = internetGateway{upnpIGD: &mockUPnPIGD{}, network: home}
	second = internetGateway{upnpIGD: &mockUPnPIGD{}, network: network{client: "10.0.0.4", gateway: "10.0.0.1"}}
	return first, second
}

func TestGateways_OfSeveralTheOneThatIsAsked(
	t *testing.T,
) {
	first, second := onTwoCards()
	testCases := []struct {
		name   string
		then   func(around *surroundings, g *gateways)
		madeAt network
		want   internetGateway
	}{
		{name: "the first at the beginning", then: func(*surroundings, *gateways) {}, want: first},
		{name: "the one the mapping was made at", then: func(*surroundings, *gateways) {}, madeAt: second.network, want: second},
		{name: "the one from before, though another answers first now", then: silentThenLater(second, first), want: first},
		{name: "the one the mapping was made at, though another was kept", then: silentThenLater(second, first), madeAt: second.network, want: second},
		{name: "another when the one from before is gone", then: silentThenLater(second), want: second},
		{name: "another when the one the mapping was made at is gone", then: silentThenLater(second), madeAt: first.network, want: second},
		{name: "whichever answers first when the one from before refused to open", want: second, then: func(around *surroundings, g *gateways) {
			g.letGo(first)
			around.found = []internetGateway{second, first}
			_ = g.again(context.Background())
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			around := athome()
			around.found = []internetGateway{first, second}
			g := newGateways(around.search, around.addresses)
			_, err := g.known(t.Context(), network{})
			require.NoError(t, err)

			tc.then(around, g)
			asked, err := g.known(t.Context(), tc.madeAt)

			require.NoError(t, err)
			assert.Equal(t, tc.want.network, asked.network)
		})
	}
}

func silentThenLater(
	found ...internetGateway,
) func(around *surroundings, g *gateways) {
	return func(around *surroundings, g *gateways) {
		g.doubt(around.found[0])
		around.found = found
	}
}

func TestGateways_OneThatDoesNotSayWhichAddressItSees(
	t *testing.T,
) {
	igd := &mockUPnPIGD{}
	around := &surroundings{ips: []string{ownIP}, found: []internetGateway{{upnpIGD: igd, network: network{client: "<nil>", gateway: homeRouter}}}}

	found, err := newGateways(around.search, around.addresses).known(t.Context(), network{})

	require.NoError(t, err)
	assert.Equal(t, internetGateway{upnpIGD: igd, network: home}, found)
}

func TestGateways_NoneToBeHad(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		around *surroundings
		want   error
	}{
		{name: "nothing answers", around: athome(), want: ErrNoIGD},
		{name: "no network", around: &surroundings{err: errNetwork}, want: errNetwork},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			g := newGateways(tc.around.search, tc.around.addresses)

			_, known := g.known(t.Context(), network{})
			again := g.again(t.Context())

			require.ErrorIs(t, known, tc.want)
			require.ErrorIs(t, again, tc.want)
		})
	}
}
