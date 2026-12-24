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
			_, _ = g.again(context.Background())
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
			known, err := g.known(t.Context())
			require.NoError(t, err)

			tc.then(around, g, known)
			_, err = g.known(t.Context())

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
	_, _ = g.known(context.Background())
	g.doubt(known)
}

func TestGateways_AReplacedOneIsFoundWhenTheOldOneIsSilent(
	t *testing.T,
) {
	old, replacement := &mockUPnPIGD{}, &mockUPnPIGD{}
	around := athome(old)
	g := newGateways(around.search, around.addresses)
	known, err := g.known(t.Context())
	require.NoError(t, err)
	around.reach("192.168.1.254", replacement)
	g.doubt(known)

	found, err := g.known(t.Context())

	require.NoError(t, err)
	assert.Equal(t, internetGateway{upnpIGD: replacement, network: network{client: ownIP, gateway: "192.168.1.254"}}, found)
}

func TestGateways_OneThatDoesNotSayWhichAddressItSees(
	t *testing.T,
) {
	igd := &mockUPnPIGD{}
	around := &surroundings{ips: []string{ownIP}, found: []internetGateway{{upnpIGD: igd, network: network{client: "<nil>", gateway: homeRouter}}}}

	found, err := newGateways(around.search, around.addresses).known(t.Context())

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

			_, known := g.known(t.Context())
			_, again := g.again(t.Context())

			require.ErrorIs(t, known, tc.want)
			require.ErrorIs(t, again, tc.want)
		})
	}
}
